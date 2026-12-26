package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	officeext "github.com/cto-up/office-ext-go"
)

const (
	// privateStart tells the token of a private link from the id of a form.
	privateStart = "p-"
	// requestApp is on the card of a request that somebody follows.
	requestApp = "ctoup_forms_request"
	inputText  = "text"
	// tellLimit is how long a visitor waits for the card to have their message.
	tellLimit = 10 * time.Second
	maxOps    = 20
)

// linkFor is the private link of an answer, 128 bits. It comes from the random
// mark of the page, so the same answer sent again has the same link.
func (s *service) linkFor(t sent) string { return privateStart + s.sign("link", t.says())[:32] }

// linkTo is on this service's own address when Office did not say the organization's.
func (o opened) linkTo(r *http.Request, token string) string {
	if o.Public == "" {
		return "https://" + r.Host + privatePath(o.in, token)
	}
	return o.Public + token
}

func privatePath(in officeext.Installation, token string) string {
	return link{in: in, id: token}.path()
}

// gone is the same for a link that is wrong, ended or erased.
func (s *service) gone(w http.ResponseWriter, r *http.Request) {
	words := spoken(r.Header.Get("Accept-Language"))
	s.answer(w, r, http.StatusNotFound, messageView(words.GoneTitle, words.Gone, "", "", words))
}

func (s *service) private(w http.ResponseWriter, r *http.Request, in officeext.Installation, token, call string) {
	p, err := s.db.link(r.Context(), in.ID, token)
	if errors.Is(err, errNoLink) {
		s.gone(w, r)
		return
	}
	l := link{in: in, id: p.form.ID, private: token}
	if err != nil {
		s.log.Error("a private link was not read", "error", err)
		s.later(w, r, opened{w: spoken(r.Header.Get("Accept-Language"))})
		return
	}
	switch {
	case p.typed != nil && call == "GET ":
		s.show(w, r, l, p)
	case p.typed == nil && slices.Contains([]string{"GET ", "GET sent", "GET replied"}, call):
		if o, ok := s.find(w, r, l); ok {
			s.request(w, r, o, p, token, http.StatusOK, s.replying(o, p), strings.TrimPrefix(call, "GET "))
		}
	case p.typed == nil && call == "POST ":
		if o, ok := s.find(w, r, l); ok {
			s.reply(w, r, o, p, token)
		}
	default:
		s.gone(w, r)
	}
}

// savedIn is what the page of a form says of its private link, nil without one.
func (s *service) savedIn(r *http.Request, o opened, token string) *linkView {
	if !strings.HasPrefix(token, privateStart) {
		return nil
	}
	p, err := s.db.link(r.Context(), o.installation, token)
	if err != nil || p.typed == nil || p.form.ID != o.ID {
		return nil
	}
	about := fmt.Sprintf(o.w.DraftAbout, o.w.day(*p.ends))
	if slices.ContainsFunc(o.Questions, func(q question) bool { return q.Kind == askFile }) {
		about += " " + o.w.DraftFiles
	}
	return &linkView{W: o.w, Address: o.linkTo(r, token), About: about, Token: token}
}

// inputs are the names of those that answer q.
func (q ask) inputs() []string {
	lines := q.Choices
	switch q.as {
	case askTitle, askFile:
		return nil
	case askGrid:
		lines = q.Rows
	case askRanking:
	default:
		return []string{q.input}
	}
	var out []string
	for _, c := range lines {
		out = append(out, q.input+"-"+c.Key)
	}
	return out
}

// readDraft is what the questions of a form take of what was typed, right or
// wrong, within the lengths of an answer.
func readDraft(typed url.Values, asks []ask, w words) (kept url.Values, wrong map[string]string, all string) {
	kept, wrong = url.Values{}, map[string]string{}
	n := 0
	for _, q := range asks {
		for _, input := range q.inputs() {
			for i, one := range typed[input] {
				one = clean(one)
				long := utf8.RuneCountInString(one)
				switch {
				case one == "" || i > len(q.Choices) || slices.Contains(kept[input], one):
				case long > q.longest():
					wrong[q.input] = fmt.Sprintf(w.TooLong, long, q.longest(), long-q.longest())
				default:
					kept.Add(input, one)
					n += long
				}
			}
		}
	}
	switch {
	case len(wrong) > 0:
	case len(kept) == 0:
		all = w.NothingYet
	case n > maxQuoted:
		all = fmt.Sprintf(w.AnswerTooLong, n, maxQuoted, n-maxQuoted)
	}
	return kept, wrong, all
}

// keepDraft answers "Continue later": the same form, with its private link.
func (s *service) keepDraft(w http.ResponseWriter, r *http.Request, o opened, d drawing) {
	if shut, err := isClosed(r.Context(), s.db.pool, o.ID); err != nil {
		s.log.Error("the answers of a form were not counted", "error", err)
		s.later(w, r, o)
		return
	} else if shut {
		s.closed(w, r, o)
		return
	}
	d.token = d.typed.Get(inputToken)
	var kept url.Values
	if kept, d.wrong, d.problem = readDraft(d.typed, d.asks, o.w); len(d.wrong) > 0 || d.problem != "" {
		s.answer(w, r, http.StatusUnprocessableEntity, d.view())
		return
	}
	token := privateStart + rand.Text()
	if d.saved != nil {
		token = d.saved.Token
	}
	err := s.db.saveDraft(r.Context(), o.form, token, s.sign("network", network(r)), kept)
	var over overDrafts
	if errors.As(err, &over) {
		d.problem = fmt.Sprintf(o.w.ByDrafts, over.most)
		s.answer(w, r, http.StatusTooManyRequests, d.view())
		return
	}
	if err == nil {
		d.saved = s.savedIn(r, o, token)
	}
	if d.saved == nil {
		s.log.Error("a draft was not kept", "error", err)
		s.later(w, r, o)
		return
	}
	d.saved.Focus = true
	s.answer(w, r, http.StatusOK, d.view())
}

func (s *service) markOf(p private) string { return "link " + strconv.FormatInt(p.id, 10) }

// replying is the one question of a request's page.
func (s *service) replying(o opened, p private) drawing {
	write := ask{question: question{ID: inputText, Label: o.w.WriteTeam, Required: true}, as: askLong, input: inputText, most: maxMessage, ours: true}
	return drawing{form: o.form, asks: []ask{write}, org: o.Name, logo: o.logo, w: o.w, token: s.mark(s.markOf(p), time.Now())}
}

// stateView is one of the three states, with the day it came to it.
type stateView struct {
	Name, Day string
	On, Past  bool
}

type messageLine struct {
	Who, Day, Text string
	Ours           bool
}

// requestView is all that a private page says of a request: no name of the
// team's, of a column, and nothing else that is on the card.
type requestView struct {
	W            words
	Lang         string
	States       []stateView
	Messages     []messageLine
	Link         linkView
	Sent, Answer bool
}

func (s *service) request(w http.ResponseWriter, r *http.Request, o opened, p private, token string, status int, d drawing, after string) {
	said, err := s.db.messages(r.Context(), p, false)
	if err != nil {
		s.log.Error("a request was not read", "error", err)
		s.later(w, r, o)
		return
	}
	until := fmt.Sprintf(o.w.FollowDone, followDays)
	if p.done != nil && p.ends != nil {
		until = fmt.Sprintf(o.w.FollowUntil, o.w.day(*p.ends))
	} else if p.ends != nil {
		until = fmt.Sprintf(o.w.FollowLatest, followDays, o.w.day(*p.ends))
	}
	v := requestView{W: o.w, Lang: o.lang, Sent: after == "sent", Answer: after == "replied",
		Link: linkView{W: o.w, Address: o.linkTo(r, token), About: o.w.FollowAbout + " " + until}}
	steps := []string{stateReceived, stateHandled, stateDone}
	on := slices.Index(steps, p.state)
	names := []string{o.Received, o.Handled, o.Done}
	for i, at := range []*time.Time{&p.sent, p.handled, p.done} {
		one := stateView{Name: strings.TrimSpace(names[i]), On: i == on, Past: i < on}
		if one.Name == "" {
			one.Name = o.w.States[steps[i]]
		}
		if at != nil && i <= on {
			one.Day = o.w.day(*at)
		}
		v.States = append(v.States, one)
	}
	for _, m := range said {
		who := o.w.You
		if m.ours {
			who = o.w.Team
		}
		v.Messages = append(v.Messages, messageLine{who, o.w.day(m.at), m.text, m.ours})
	}
	page := d.view()
	page.Request, page.Later, page.Heading, page.Intro = &v, false, o.w.RequestTitle, page.Heading
	if v.Sent {
		page.Heading, page.Start, page.Intro = o.w.SentTitle, true, strings.TrimSpace(o.Thanks)
		if page.Intro == "" {
			page.Intro = o.w.Thanks
		}
		page.Again = link{in: o.in, id: o.ID}.path()
	}
	if page.Problem == "" {
		page.Title = page.Heading
	}
	s.answer(w, r, status, page)
}

func (s *service) reply(w http.ResponseWriter, r *http.Request, o opened, p private, token string) {
	r.Body = http.MaxBytesReader(w, r.Body, maxSent)
	d := s.replying(o, p)
	t, err := s.read(w, r, o, d.asks)
	if err != nil {
		s.unread(w, r, o, err)
		return
	}
	d.typed = t.typed
	if d.token, d.problem = s.robot(s.markOf(p), d.typed, o.w); d.problem != "" {
		s.request(w, r, o, p, token, http.StatusUnprocessableEntity, d, "")
		return
	}
	var a answer
	if a, d.wrong, d.problem = readAnswer(d.typed, d.asks, o.w); len(d.wrong) > 0 || d.problem != "" {
		s.request(w, r, o, p, token, http.StatusUnprocessableEntity, d, "")
		return
	}
	_, err = s.db.addMessage(r.Context(), p, message{element: "r-" + s.sign("message", t.says())[:32], text: a.Values[0].Shown})
	var over overError
	switch {
	case errors.Is(err, errNoLink):
		s.gone(w, r)
		return
	case errors.As(err, &over):
		w.Header().Set("Retry-After", strconv.Itoa(int(over.wait.Seconds())+1))
		d.problem = fmt.Sprintf(o.w.ByMessages, over.most, o.w.in(over.wait))
	case errors.Is(err, errManyMessages):
		d.problem = fmt.Sprintf(o.w.ManyMessages, maxMessages)
	case err != nil:
		s.log.Error("a message was not kept", "error", err)
		s.later(w, r, o)
		return
	}
	if d.problem != "" {
		s.request(w, r, o, p, token, http.StatusTooManyRequests, d, "")
		return
	}
	if p.card != "" {
		ctx, cancel := context.WithTimeout(r.Context(), tellLimit)
		defer cancel()
		if err := s.tellCard(ctx, o.in, p); errors.Is(err, errNoLink) {
			s.gone(w, r)
			return
		} else if err != nil {
			s.log.Warn("the card of a message waits", "office", codeOf(err), "error", err)
		}
	}
	http.Redirect(w, r, privatePath(o.in, token)+"/replied", http.StatusSeeOther)
}

// requestElement says on the card that somebody follows it.
type requestElement struct {
	Type string    `json:"type"`
	At   time.Time `json:"at"`
	From string    `json:"from"`
}

type replyElement struct {
	Type string    `json:"type"`
	At   time.Time `json:"at"`
	Text string    `json:"text"`
}

// tellCard puts on the card what the visitor wrote. A card that is no longer
// there ends the link: nobody would read them.
func (s *service) tellCard(ctx context.Context, in officeext.Installation, p private) error {
	left, err := s.db.messages(ctx, p, true)
	if err != nil {
		return err
	}
	ops := []officeext.Op{officeext.Put("request", requestElement{"request", p.sent, p.email})}
	for _, m := range left {
		ops = append(ops, officeext.Put(m.element, replyElement{"reply", m.at, m.text}))
	}
	for some := range slices.Chunk(ops, maxOps) {
		if _, err := in.Office.Apply(ctx, p.card, requestApp, some...); codeOf(err) == "not_found" {
			return errors.Join(errNoLink, s.db.dropLink(ctx, p))
		} else if err != nil {
			return err
		}
	}
	return s.db.told(context.WithoutCancel(ctx), p, left)
}

// tell has the cards of some requests hear what is new.
func (s *service) tell(ctx context.Context, all *officeext.Installations) (int, error) {
	by, ids, err := installed(ctx, all)
	if err != nil {
		return 0, err
	}
	due, err := s.db.dueLinks(ctx, ids, atOnce)
	if err != nil {
		return 0, err
	}
	var each sync.WaitGroup
	for _, t := range due {
		each.Go(func() {
			ctx, cancel := context.WithTimeout(ctx, cardLimit)
			defer cancel()
			err := s.tellCard(ctx, by[t.form.installation], t.private)
			if err == nil || errors.Is(err, errNoLink) {
				return
			}
			s.log.Warn("the card of a request waits", "installation", t.form.installation, "attempts", t.attempts, "office", codeOf(err), "error", err)
			if err := s.db.tellLater(context.WithoutCancel(ctx), t.private, min(s.retry<<min(t.attempts-1, 20), longestWait)); err != nil {
				s.log.Error("a request was not put off", "error", err)
			}
		})
	}
	each.Wait()
	return len(due), nil
}

// Event follows the cards of requests: where they are, and what the team writes.
func (s *service) Event(ctx context.Context, in officeext.Installation, e officeext.Event) error {
	switch {
	case e.Name == "item.moved":
		return s.cardMoved(ctx, in, e.Data.ID, e.OccurredAt)
	case e.Name == "app.changed" && e.Data.App == requestApp:
		return s.teamWrote(ctx, in, e.Data.ID)
	}
	return nil
}

func (s *service) cardMoved(ctx context.Context, in officeext.Installation, card string, at time.Time) error {
	p, err := s.db.followed(ctx, in.ID, card)
	if errors.Is(err, errNoLink) {
		return nil
	}
	if err != nil {
		return err
	}
	var now struct{ Status string }
	if err := in.Office.Call(ctx, "office_get_item", map[string]string{"id": card}, &now); slices.Contains(shut, codeOf(err)) {
		return nil
	} else if err != nil {
		return err
	}
	state := stateHandled
	switch now.Status {
	case "TODO":
		state = stateReceived
	case "DONE":
		state = stateDone
	}
	return s.db.moved(ctx, p, state, at)
}

// Why a message of the team did not go.
const (
	notPerson = "person"
	notEmpty  = "empty"
	notLong   = "long"
	notDay    = "day"
	notFull   = "full"
	notEnded  = "ended"
)

// teamWrote sends what somebody of the team wrote on the card, once, and says
// beside it what became of it.
func (s *service) teamWrote(ctx context.Context, in officeext.Installation, card string) error {
	st, err := in.Office.State(ctx, card, requestApp)
	if slices.Contains(shut, codeOf(err)) {
		return nil
	}
	if err != nil {
		return err
	}
	p, err := s.db.followed(ctx, in.ID, card)
	ended := errors.Is(err, errNoLink)
	if err != nil && !ended {
		return err
	}
	before := map[string]message{}
	if !ended {
		all, err := s.db.messages(ctx, p, false)
		if err != nil {
			return err
		}
		for _, m := range all {
			before[m.element] = m
		}
	}
	var ops []officeext.Op
	for _, id := range slices.Sorted(maps.Keys(st.Elements)) {
		var m struct{ Type, Text, Status string }
		if json.Unmarshal(st.Elements[id], &m) != nil || m.Type != "message" || st.Writers[id].Kind == officeext.WriterExtension {
			continue
		}
		sent, was := before[id]
		if !was {
			var why string
			if sent, why, err = s.sendMessage(ctx, p, ended, id, m.Text, st.Writers[id].Kind); err != nil {
				return err
			}
			if why != "" {
				ops = append(ops, officeext.Patch(id, map[string]any{"status": "refused", "reason": why}))
				continue
			}
		}
		if sent.ours {
			ops = append(ops, officeext.Patch(id, map[string]any{"status": "sent", "reason": "", "text": sent.text, "at": sent.at}))
		}
	}
	for some := range slices.Chunk(ops, maxOps) {
		if _, err := in.Office.Apply(ctx, card, requestApp, some...); err != nil {
			return err
		}
	}
	return nil
}

func (s *service) sendMessage(ctx context.Context, p private, ended bool, id, text, by string) (m message, why string, err error) {
	m = message{element: id, ours: true, text: clean(text)}
	switch {
	case by != officeext.WriterPerson:
		return m, notPerson, nil
	case ended:
		return m, notEnded, nil
	case m.text == "":
		return m, notEmpty, nil
	case utf8.RuneCountInString(m.text) > maxMessage:
		return m, notLong, nil
	}
	m.at, err = s.db.addMessage(ctx, p, m)
	var over overError
	switch {
	case errors.As(err, &over):
		return m, notDay, nil
	case errors.Is(err, errManyMessages):
		return m, notFull, nil
	case errors.Is(err, errNoLink):
		return m, notEnded, nil
	}
	return m, "", err
}
