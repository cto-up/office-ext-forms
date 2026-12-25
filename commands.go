package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"slices"

	officeext "github.com/cto-up/office-ext-go"
)

// maxPreviewLogo is what the page Forms gets of a logo: Office gives a page
// 256 KB in all.
const maxPreviewLogo = 60 << 10

var (
	saidDone    = officeext.Text{"en": "Done.", "fr": "C'est fait."}
	saidSaved   = officeext.Text{"en": "Saved.", "fr": "Enregistré."}
	saidDeleted = officeext.Text{"en": "Deleted.", "fr": "Supprimé."}

	noForm = problem("", "This form is not there any more. Somebody of the team may have deleted it.", "Ce formulaire n'existe plus. Quelqu'un de l'équipe l'a peut-être supprimé.")
	change = problem("version",
		"Somebody else saved this form while you changed it. Copy what you typed, then open the form again.",
		"Quelqu'un d'autre a enregistré ce formulaire pendant que vous le changiez. Copiez votre texte, puis rouvrez le formulaire.")
)

func explained(err error) error {
	switch {
	case errors.Is(err, errNoForm):
		return noForm
	case errors.Is(err, errChanged):
		return change
	case errors.Is(err, errFull):
		return problem("",
			fmt.Sprintf("Your team has %d forms, the limit. Delete one first.", maxForms),
			fmt.Sprintf("Votre équipe a %d formulaires, la limite. Supprimez-en un d'abord.", maxForms))
	case errors.Is(err, errWaiting):
		return problem("",
			"Some answers do not have their card yet. Try again in a few minutes, so that none is lost.",
			"Des réponses n'ont pas encore leur carte. Réessayez dans quelques minutes, pour qu'aucune ne soit perdue.")
	}
	return err
}

type summary struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	counts
}

func (s *service) list(ctx context.Context, in officeext.Installation, run officeext.Run) (string, error) {
	forms, err := s.db.list(ctx, in.ID, run.TeamID)
	if err != nil {
		return "", err
	}
	out := make([]summary, len(forms))
	for i, f := range forms {
		out[i] = summary{f.ID, f.Title, f.counts}
	}
	return saidDone.In(run.Locale), run.SetData(map[string]any{"forms": out})
}

// askableField is a field a form may ask, with its question as visitors see it.
type askableField struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
	HTML  string `json:"html"`
}

// openForm is all the page Forms needs of one form. Page has the marks
// data-title, data-intro and data-question, where the page puts what is typed.
type openForm struct {
	Form    form           `json:"form"`
	Address string         `json:"address,omitempty"`
	Fields  []askableField `json:"fields"`
	Page    string         `json:"page"`
	CSS     string         `json:"css"`
	Counts  counts         `json:"counts"`
	Limits  map[string]int `json:"limits"`
}

func (s *service) open(ctx context.Context, in officeext.Installation, run officeext.Run) (string, error) {
	var input struct{ ID string }
	if err := json.Unmarshal(run.Input, &input); err != nil {
		return "", err
	}
	fields, err := s.fieldsNow(ctx, in, run.TeamID)
	if err != nil {
		return "", err
	}
	f := form{lang: wordsIn(run.Locale).Lang}
	if input.ID != "" {
		if f, err = s.db.form(ctx, in.ID, run.TeamID, input.ID); err != nil {
			return "", explained(err)
		}
	} else if own, ok := fieldByKey(fields, fieldMessage); ok {
		f.Questions = []question{{Key: own.Key, Label: own.Label, Required: true}}
	}
	return s.give(ctx, in, run, f, fields, saidDone)
}

// fieldsNow asks Office, and has the public page follow at once.
func (s *service) fieldsNow(ctx context.Context, in officeext.Installation, team string) ([]field, error) {
	fields, err := fieldsOf(ctx, in, team)
	if err == nil {
		s.places.put(in.ID, team, place{open: true, in: in, fields: fields})
	}
	return fields, err
}

func (s *service) give(ctx context.Context, in officeext.Installation, run officeext.Run, f form, fields []field, said officeext.Text) (string, error) {
	w := wordsIn(run.Locale)
	d := s.previewOf(ctx, in, f, fields, w)
	page, err := draw("body", d.view())
	if err != nil {
		return "", err
	}
	out := openForm{Form: f, Page: page, CSS: pageCSS, Fields: []askableField{}, Counts: counts{Refused: map[string]int{}}, Limits: map[string]int{"title": maxTitle, "intro": maxIntro, "thanks": maxThanks, "questions": maxQuestions}}
	for _, on := range fields {
		html, err := draw("question", viewOf(on, false, nil, w))
		if err != nil {
			return "", err
		}
		out.Fields = append(out.Fields, askableField{on.Key, on.Label, on.Kind, html})
	}
	if f.ID != "" {
		if public := s.brandOf(ctx, in).Public; public != "" {
			out.Address = public + f.ID
		}
		if out.Counts, err = s.db.counts(ctx, f); err != nil {
			return "", err
		}
	}
	return said.In(run.Locale), run.SetData(out)
}

func (s *service) previewOf(ctx context.Context, in officeext.Installation, f form, fields []field, w words) drawing {
	now, required, _ := f.asked(fields)
	b := s.brandOf(ctx, in)
	d := drawing{form: f, fields: now, required: required, org: b.Name, w: w}
	if b.Logo != nil && len(b.Logo) <= maxPreviewLogo {
		d.logo = template.URL("data:" + b.LogoType + ";base64," + base64.StdEncoding.EncodeToString(b.Logo))
	}
	return d
}

func (s *service) save(ctx context.Context, in officeext.Installation, run officeext.Run) (string, error) {
	var input struct{ Form string }
	var sent struct {
		ID      string
		Version int
	}
	if err := json.Unmarshal(run.Input, &input); err != nil {
		return "", err
	}
	if err := json.Unmarshal([]byte(input.Form), &sent); err != nil {
		return "", err
	}
	fields, err := s.fieldsNow(ctx, in, run.TeamID)
	if err != nil {
		return "", err
	}
	var was form
	if sent.ID != "" {
		if was, err = s.db.form(ctx, in.ID, run.TeamID, sent.ID); err != nil {
			return "", explained(err)
		}
		if was.Version != sent.Version {
			return "", change
		}
	}
	f, err := readForm(input.Form, fields, was)
	if err != nil {
		return "", err
	}
	f.installation, f.team, f.author, f.lang = in.ID, run.TeamID, run.By.ID, wordsIn(run.Locale).Lang
	if f, err = s.db.save(ctx, f); err != nil {
		return "", explained(err)
	}
	return s.give(ctx, in, run, f, fields, saidSaved)
}

// tried is what became of a try: the page a visitor would see next, and the card.
type tried struct {
	Page string    `json:"page"`
	Card *testCard `json:"card,omitempty"`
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

// try is a visitor's way, by somebody of the team: the same checks, the same
// card, made as them.
func (s *service) try(ctx context.Context, in officeext.Installation, run officeext.Run) (string, error) {
	var input struct{ ID, Answers string }
	var typed url.Values
	if err := json.Unmarshal(run.Input, &input); err != nil {
		return "", err
	}
	if err := json.Unmarshal([]byte(input.Answers), &typed); err != nil {
		return "", err
	}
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
	if a, d.wrong, d.problem = readAnswer(typed, d.fields, d.required, w); len(d.wrong) > 0 || d.problem != "" {
		page, err := draw("body", d.view())
		if err != nil {
			return "", err
		}
		return saidDone.In(run.Locale), run.SetData(tried{Page: page})
	}
	ref := newRef()
	card := cardOf(f, a, fields, ref, true)
	id, err := run.AsPerson.CreateCard(ctx, card)
	if err != nil {
		return "", err
	}
	if err := s.db.addTest(ctx, f, ref, id); err != nil {
		return "", err
	}
	page, err := draw("body", sentView(f, d.org, d.logo, "", w))
	if err != nil {
		return "", err
	}
	from := officeext.Text{"en": "From (not checked)", "fr": "De (non vérifié)"}
	out := tried{Page: page, Card: &testCard{ID: id, URL: in.OfficeURL + "/i/" + id, Title: card.Title, Tag: testTag, Values: []shown{{from.In(run.Locale), a.Email}}}}
	for _, v := range a.Values {
		out.Card.Values = append(out.Card.Values, shown{v.Label, v.Shown})
	}
	return saidDone.In(run.Locale), run.SetData(out)
}

func (s *service) deleteTest(ctx context.Context, in officeext.Installation, run officeext.Run) (string, error) {
	var input struct{ Card string }
	if err := json.Unmarshal(run.Input, &input); err != nil {
		return "", err
	}
	if yes, err := s.db.isTest(ctx, in.ID, run.TeamID, input.Card); err != nil {
		return "", err
	} else if !yes {
		return "", problem("", "This is not a test card of your team. Nothing was deleted.", "Ce n'est pas une carte de test de votre équipe. Rien n'a été supprimé.")
	}
	err := run.AsPerson.Call(ctx, "office_delete_item", map[string]string{"id": input.Card}, nil)
	switch code := codeOf(err); {
	case slices.Contains([]string{"pass_not_allowed", "action_not_allowed"}, code):
		return "", problem("", "Forms may not delete cards here. Open the card, and delete it there.", "Formulaires ne peut pas supprimer de carte ici. Ouvrez la carte, et supprimez-la.")
	case err != nil && code != "not_found":
		return "", err
	}
	return saidDeleted.In(run.Locale), s.db.forgetTest(ctx, in.ID, input.Card)
}

func (s *service) delete(ctx context.Context, in officeext.Installation, run officeext.Run) (string, error) {
	var input struct{ ID string }
	if err := json.Unmarshal(run.Input, &input); err != nil {
		return "", err
	}
	if err := s.db.delete(ctx, in.ID, run.TeamID, input.ID); err != nil {
		return "", explained(err)
	}
	return saidDeleted.In(run.Locale), nil
}
