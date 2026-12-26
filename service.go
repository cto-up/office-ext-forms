package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	officeext "github.com/cto-up/office-ext-go"
)

const (
	page         = "forms"
	fieldFrom    = "ctoup_forms_from"
	fieldMessage = "ctoup_forms_message"
	fieldPerson  = "ctoup_forms_asked_by"
)

// service is the extension.
type service struct {
	db  *store
	log *slog.Logger
	// key makes the hashes and the marks of this file's sign.
	key    []byte
	client *http.Client

	all    atomic.Pointer[officeext.Installations]
	places *cache[place]
	brands *cache[brand]

	// unnamed counts who sends to anonymous forms, and is never written down.
	unnamed hourly

	wake chan struct{}
	// sending holds a place for each answer with files that arrives.
	sending chan struct{}
	every   time.Duration
	retry   time.Duration
	minFill time.Duration
}

func newService(db *store, log *slog.Logger, key []byte) *service {
	if len(key) == 0 {
		key = make([]byte, sha256.Size)
		_, _ = rand.Read(key)
	}
	return &service{
		db: db, log: log, key: key,
		client: &http.Client{Timeout: brandLimit, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		places: newCache[place](30 * time.Second), brands: newCache[brand](10 * time.Minute),
		wake: make(chan struct{}, 1), sending: make(chan struct{}, atOnceSent), every: 5 * time.Second, retry: 5 * time.Second, minFill: 2 * time.Second,
	}
}

// sign is what only this service can write about these texts. Of an address, it
// tells whether two are the same and nothing else.
func (s *service) sign(texts ...string) string {
	raw, _ := json.Marshal(texts)
	h := hmac.New(sha256.New, s.key)
	h.Write([]byte("ctoup_forms"))
	h.Write(raw)
	return hex.EncodeToString(h.Sum(nil))
}

func (s *service) Check(context.Context, officeext.Installation, json.RawMessage) (officeext.CheckResult, error) {
	return officeext.CheckResult{}, nil
}

func (s *service) Configure(_ context.Context, in officeext.Installation, _ json.RawMessage) error {
	s.forgetPlaces(in)
	return nil
}

// Removed keeps the forms and closes them: a removed installation is no longer
// in the kit's list.
func (s *service) Removed(_ context.Context, in officeext.Installation) error {
	s.forgetPlaces(in)
	return nil
}

// Erase has nothing to delete: the rows go with the kit's own of the installation.
func (s *service) Erase(_ context.Context, in officeext.Installation) error {
	s.forgetPlaces(in)
	return nil
}

func (s *service) forgetPlaces(in officeext.Installation) {
	s.places.forget(in.ID)
	s.brands.forget(in.ID)
}

func (s *service) Usage(ctx context.Context, in officeext.Installation) ([]officeext.Count, error) {
	forms, answers, err := s.db.usage(ctx, in.ID)
	return []officeext.Count{
		{Label: officeext.Text{"en": "forms", "fr": "formulaires"}, N: forms},
		{Label: officeext.Text{"en": "answers", "fr": "réponses"}, N: answers},
	}, err
}

func (s *service) Commands() map[string]officeext.Command {
	return map[string]officeext.Command{
		"ctoup_forms_list": s.list, "ctoup_forms_open": s.open, "ctoup_forms_save": s.save,
		"ctoup_forms_send": s.send, "ctoup_forms_delete": s.delete,
		"ctoup_forms_answers": s.answers, "ctoup_forms_export": s.export,
		"ctoup_forms_meeting":  s.meeting,
		"ctoup_forms_describe": officeext.Things(s.things), "ctoup_forms_find": officeext.Things(s.things),
	}
}
