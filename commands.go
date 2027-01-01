package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"slices"
	"time"

	officeext "github.com/cto-up/office-ext-go"
)

// maxPreviewLogo is what the page Forms gets of a logo: Office gives a page
// 256 KB in all.
const maxPreviewLogo = 60 << 10

var (
	saidDone    = officeext.Text{"en": "Done.", "fr": "C'est fait."}
	saidSaved   = officeext.Text{"en": "Saved.", "fr": "Enregistré."}
	saidDeleted = officeext.Text{"en": "Deleted.", "fr": "Supprimé."}

	saidSent = officeext.Text{"en": "Sent.", "fr": "Envoyé."}

	noForm = problem("", "This form is not there any more. Somebody of the team may have deleted it.", "Ce formulaire n'existe plus. Quelqu'un de l'équipe l'a peut-être supprimé.")
)

func explained(err error) error {
	switch {
	case errors.Is(err, errNoForm):
		return noForm
	case errors.Is(err, errFull):
		return problem("",
			fmt.Sprintf("Your team has %d forms, the limit. Delete one first.", maxForms),
			fmt.Sprintf("Votre équipe a %d formulaires, la limite. Supprimez-en un d'abord.", maxForms))
	case errors.Is(err, errWaiting):
		return problem("",
			"Some answers do not have their card, or its files, yet. Try again in a few minutes, so that none is lost.",
			"Des réponses n'ont pas encore leur carte, ou ses fichiers. Réessayez dans quelques minutes, pour qu'aucune ne soit perdue.")
	}
	return err
}

// listedForm is a form in the list of the page Forms.
type listedForm struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Closed bool   `json:"closed"`
	counts
}

func (s *service) list(ctx context.Context, in officeext.Installation, run officeext.Run) (string, error) {
	if run.TeamID == "" {
		return s.listForAgent(ctx, in, run)
	}
	forms, err := s.db.list(ctx, in.ID, run.TeamID)
	if err != nil {
		return "", err
	}
	out := make([]listedForm, len(forms))
	for i, f := range forms {
		out[i] = listedForm{f.ID, f.Title, f.closed(f.came, time.Now()), f.counts}
	}
	toAnswer, err := s.db.answerable(ctx, in.ID, run.TeamID)
	if err != nil {
		return "", err
	}
	return saidDone.In(run.Locale), run.SetData(map[string]any{"forms": out, "toAnswer": toAnswer})
}

// openForm is all the page Forms needs to change one form.
type openForm struct {
	Form    form   `json:"form"`
	Address string `json:"address,omitempty"`
	// Fields are those of the board that a form may ask.
	Fields []field        `json:"fields"`
	Org    string         `json:"org"`
	Logo   template.URL   `json:"logo,omitempty"`
	Counts counts         `json:"counts"`
	Limits map[string]int `json:"limits"`
	// Words are those the public page adds to the author's.
	Words map[string]string `json:"words"`
	// FileKinds are the kinds of files a question may take, by their key.
	FileKinds map[string]string `json:"fileKinds"`
	// Teams are those of who asks that have Forms: no other opens its page.
	Teams []teamRef `json:"teams"`
	// Team is the form's own.
	Team string `json:"team"`
}

type teamRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func teamsOf(ctx context.Context, run officeext.Run) ([]teamRef, error) {
	var all struct {
		Boards []struct {
			TeamID string `json:"teamId"`
			Name   string `json:"name"`
		} `json:"boards"`
	}
	out := []teamRef{}
	err := run.AsPerson.Call(ctx, "office_list_boards", map[string]any{}, &all)
	for _, b := range all.Boards {
		if b.TeamID != "" {
			out = append(out, teamRef{b.TeamID, b.Name})
		}
	}
	return out, err
}

func pageWords(w words, org string) map[string]string {
	return map[string]string{
		"optional": w.Optional, "send": w.Send, "choose": w.Choose, "untitled": w.Untitled, "email": w.Email, "emailHint": w.EmailHint,
		"privacy": pageView{W: w, Org: org}.Privacy(), "sent": w.SentTitle, "thanks": w.Thanks,
		"list": w.ListHint, "number": w.NumberHint, "oneFile": w.OneFile, "manyFiles": w.ManyFiles, "ranking": w.RankingHint, "grid": w.GridHint,
		"received": w.States[stateReceived], "handled": w.States[stateHandled], "done": w.States[stateDone],
		"most": w.MostHint, "between": w.Between, "atLeast": w.AtLeast, "atMost": w.AtMost,
	}
}

var limits = map[string]int{
	"title": maxTitle, "intro": maxIntro, "thanks": maxThanks, "questions": maxQuestions, "form": maxForm,
	"label": maxLabel, "help": maxHelp, "choices": maxChoices, "choice": maxChoice, "rows": maxRows, "columns": maxColumns, "end": maxEnd, "scale": maxScale,
	"files": maxFiles, "rules": maxRules, "ruleValue": maxRuleValue, "fileMegabytes": maxFile >> 20,
	"closing": maxClosing, "contact": maxContact, "maxAnswers": maxAnswers, "address": maxAddress, "state": maxState,
	"teams": maxTeams, "sites": maxSites, "site": maxSite, "group": group,
}

func (s *service) open(ctx context.Context, in officeext.Installation, run officeext.Run) (string, error) {
	var input struct{ ID, View string }
	if err := json.Unmarshal(run.Input, &input); err != nil {
		return "", err
	}
	if (input.View == "meeting") != (run.MeetingID != "") {
		return "", noForm
	}
	switch input.View {
	case "meeting":
		return s.panel(ctx, in, run)
	case "try":
		return s.preview(ctx, in, run, input.ID)
	case "answer":
		return s.ask(ctx, in, run, input.ID)
	}
	fields, err := s.fieldsNow(ctx, in, run.TeamID)
	if err != nil {
		return "", err
	}
	teams, err := teamsOf(ctx, run)
	if err != nil {
		return "", err
	}
	w := wordsIn(run.Locale)
	brand := s.brandOf(ctx, in)
	out := openForm{Form: form{Questions: []question{}, settings: usual}, Teams: teams, Team: run.TeamID, Fields: fields, Org: brand.Name, Logo: previewLogo(brand), Counts: counts{Refused: map[string]int{}}, Limits: limits, Words: pageWords(w, brand.Name), FileKinds: w.FileKinds}
	if input.ID != "" {
		if out.Form, err = s.db.form(ctx, in.ID, run.TeamID, input.ID); err != nil {
			return "", explained(err)
		}
		if out.Counts, err = s.db.counts(ctx, out.Form); err != nil {
			return "", err
		}
		out.Address = addressOf(in, brand, out.Form)
	}
	return saidDone.In(run.Locale), run.SetData(out)
}

// addressOf is the link to give: that of the page in Office for a form that
// only members answer.
func addressOf(in officeext.Installation, b brand, f form) string {
	if f.Audience != toPublic {
		return insideURL(in, f)
	}
	if b.Public == "" {
		return ""
	}
	return b.Public + f.ID
}

// fieldsNow asks Office, and has the public page follow at once.
func (s *service) fieldsNow(ctx context.Context, in officeext.Installation, team string) ([]field, error) {
	fields, err := fieldsOf(ctx, in, team)
	if err == nil {
		s.places.put(in.ID, team, place{open: true, in: in, fields: fields})
	}
	return fields, err
}

func previewLogo(b brand) template.URL {
	if b.Logo == nil || len(b.Logo) > maxPreviewLogo {
		return ""
	}
	return template.URL("data:" + b.LogoType + ";base64," + base64.StdEncoding.EncodeToString(b.Logo))
}

func (s *service) previewOf(ctx context.Context, in officeext.Installation, f form, fields []field, w words) drawing {
	b := s.brandOf(ctx, in)
	return opened{form: f, place: place{in: in, fields: fields}, brand: b, w: w, logo: previewLogo(b)}.drawing()
}

// preview is the form as those who answer get it, for who tries it.
func (s *service) preview(ctx context.Context, in officeext.Installation, run officeext.Run, id string) (string, error) {
	f, err := s.db.form(ctx, in.ID, run.TeamID, id)
	if err != nil {
		return "", explained(err)
	}
	fields, err := s.fieldsNow(ctx, in, run.TeamID)
	if err != nil {
		return "", err
	}
	page, err := draw("body", s.previewOf(ctx, in, f, fields, wordsIn(run.Locale)).view())
	if err != nil {
		return "", err
	}
	return saidDone.In(run.Locale), run.SetData(tried{Page: page})
}

// savedForm is the form after a change, with what others changed in it.
type savedForm struct {
	Form    form   `json:"form"`
	Address string `json:"address,omitempty"`
}

func (s *service) save(ctx context.Context, in officeext.Installation, run officeext.Run) (string, error) {
	var input struct{ Change string }
	if err := json.Unmarshal(run.Input, &input); err != nil {
		return "", err
	}
	c, err := readChange(input.Change)
	if err != nil {
		return "", err
	}
	fields, err := s.fieldsNow(ctx, in, run.TeamID)
	if err != nil {
		return "", err
	}
	empty := form{settings: usual, installation: in.ID, team: run.TeamID, author: run.By.ID, lang: wordsIn(run.Locale).Lang}
	f, err := s.db.save(ctx, empty, c.ID, func(was form, answers int) (form, error) {
		now, err := c.apply(was)
		if err != nil {
			return now, err
		}
		if err := now.mayTurn(was, answers); err != nil {
			return now, err
		}
		return now, now.check(fields, was)
	})
	if err != nil {
		return "", explained(err)
	}
	// Somebody else may have the form open. If they are not told, they are at
	// their next save.
	_ = in.Office.PageChanged(ctx, officeext.PageChange{Page: page, TeamID: run.TeamID})
	return saidSaved.In(run.Locale), run.SetData(savedForm{f, addressOf(in, s.brandOf(ctx, in), f)})
}

// tried is what became of a try: the page a visitor would see next, and the card.
type tried struct {
	Page string    `json:"page"`
	Card *testCard `json:"card,omitempty"`
	// Answer is what a form without cards would keep.
	Answer []shown `json:"answer,omitempty"`
	// Sent says that Page thanks for an answer that is kept, and Edit that who
	// asks may change the form.
	Sent bool `json:"sent,omitempty"`
	Edit bool `json:"edit,omitempty"`
	// Public is a form that nobody answers inside Office.
	Public bool   `json:"public,omitempty"`
	Title  string `json:"title,omitempty"`
	// Address is where a public form is answered.
	Address string `json:"address,omitempty"`
}

type testCard struct {
	ID    string `json:"id"`
	URL   string `json:"url"`
	Title string `json:"title"`
	Tag   string `json:"tag"`
	// Values are what the fields hold, the address first.
	Values []shown `json:"values"`
}

type shown struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

// sentInside is an answer from a page of Office.
type sentInside struct {
	ID, Answers string
	Files       []string
	Test        bool
	typed       url.Values
}

func (s *service) send(ctx context.Context, in officeext.Installation, run officeext.Run) (string, error) {
	var input sentInside
	if err := json.Unmarshal(run.Input, &input); err != nil {
		return "", err
	}
	if err := json.Unmarshal([]byte(input.Answers), &input.typed); err != nil {
		return "", err
	}
	if input.Test {
		return s.try(ctx, in, run, input)
	}
	return s.answerInside(ctx, in, run, input)
}

// try is a visitor's way, by somebody of the team: the same checks, the same
// card, made as them.
func (s *service) try(ctx context.Context, in officeext.Installation, run officeext.Run, input sentInside) (string, error) {
	typed := input.typed
	f, err := s.db.form(ctx, in.ID, run.TeamID, input.ID)
	if err != nil {
		return "", explained(err)
	}
	fields, err := s.fieldsNow(ctx, in, run.TeamID)
	if err != nil {
		return "", err
	}
	w := wordsIn(run.Locale)
	d := s.previewOf(ctx, in, f, fields, w)
	var a answer
	d.typed = typed
	if err := s.pickedFiles(ctx, run, f, d.asks, typed, input.Files, w); err != nil {
		return "", err
	}
	var joined []string
	defer func() { s.forgetFiles(ctx, d.unused(joined)...) }()
	if a, d.wrong, d.problem = readAnswer(typed, d.asks, w); len(d.wrong) > 0 || d.problem != "" {
		page, err := draw("body", d.view())
		if err != nil {
			return "", err
		}
		return saidDone.In(run.Locale), run.SetData(tried{Page: page})
	}
	var values []shown
	if a.Email != "" {
		from := officeext.Text{"en": "From (not checked)", "fr": "De (non vérifié)"}
		values = append(values, shown{from.In(run.Locale), a.Email})
	}
	for _, v := range a.Values {
		values = append(values, shown{v.Label, v.Shown})
	}
	thanks, err := draw("body", sentView(f, d.org, d.logo, "", w))
	if err != nil {
		return "", err
	}
	if f.Destination == toAnswers {
		return saidDone.In(run.Locale), run.SetData(tried{Page: thanks, Answer: values})
	}
	ref := newRef()
	card := cardOf(f, a, fields, ref, true)
	id, err := run.AsPerson.CreateCard(ctx, card)
	if err != nil {
		return "", err
	}
	if err := s.db.addTest(ctx, f, ref, id, a.files); err != nil {
		return "", err
	}
	joined = a.files
	return saidDone.In(run.Locale), run.SetData(tried{Page: thanks, Card: &testCard{ID: id, URL: cardURL(in, id), Title: card.Title, Tag: testTag, Values: values}})
}

// pickedFiles keeps those somebody picked in the page Forms: typed has their ids,
// under the name of their question.
func (s *service) pickedFiles(ctx context.Context, run officeext.Run, f form, asks []ask, typed url.Values, picked []string, w words) error {
	for i := range asks {
		q := &asks[i]
		if q.as != askFile {
			continue
		}
		for _, id := range typed[q.input] {
			if !slices.Contains(picked, id) {
				return errNotOurs
			}
			if len(q.sent) == q.most {
				q.sent = append(q.sent, sentFile{})
				continue
			}
			file, err := run.File(ctx, id)
			if err != nil {
				return err
			}
			kept, err := s.keepFile(ctx, f, *q, file.Name, bytes.NewReader(file.Data), w)
			if errors.Is(err, errNoRoom) {
				return problem("", english.NoRoom, french.NoRoom)
			}
			if err != nil {
				return err
			}
			q.sent = append(q.sent, kept)
		}
	}
	return nil
}

func (s *service) deleteTest(ctx context.Context, in officeext.Installation, run officeext.Run, card string) (string, error) {
	if yes, err := s.db.isTest(ctx, in.ID, run.TeamID, card); err != nil {
		return "", err
	} else if !yes {
		return "", problem("", "This is not a test card of your team. Nothing was deleted.", "Ce n'est pas une carte de test de votre équipe. Rien n'a été supprimé.")
	}
	err := run.AsPerson.Call(ctx, "office_delete_item", map[string]string{"id": card}, nil)
	switch code := codeOf(err); {
	case slices.Contains([]string{"pass_not_allowed", "action_not_allowed"}, code):
		return "", problem("", "Forms may not delete cards here. Open the card, and delete it there.", "Formulaires ne peut pas supprimer de carte ici. Ouvrez la carte, et supprimez-la.")
	case err != nil && code != "not_found":
		return "", err
	}
	return saidDeleted.In(run.Locale), s.db.forgetTest(ctx, in.ID, card)
}

// delete is for one thing at a time: a form, the card of a try, or what an
// email address sent.
func (s *service) delete(ctx context.Context, in officeext.Installation, run officeext.Run) (string, error) {
	var input struct{ ID, Card, Email string }
	if err := json.Unmarshal(run.Input, &input); err != nil {
		return "", err
	}
	switch {
	case input.ID != "" && input.Card == "" && input.Email == "":
	case input.Card != "" && input.ID == "" && input.Email == "":
		return s.deleteTest(ctx, in, run, input.Card)
	case input.Email != "" && input.ID == "" && input.Card == "":
		return s.erase(ctx, in, run)
	default:
		return "", errNotOurs
	}
	if err := s.db.delete(ctx, in.ID, run.TeamID, input.ID); err != nil {
		return "", explained(err)
	}
	return saidDeleted.In(run.Locale), nil
}
