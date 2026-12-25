package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"

	officeext "github.com/cto-up/office-ext-go"
)

// What a form holds at most, in characters. The page Forms reads them with
// the form.
const (
	maxTitle     = 100
	maxIntro     = 1000
	maxThanks    = 500
	maxQuestions = 20
	// maxForms is for one team.
	maxForms = 100
)

// question is a field of the board that a form asks. Label is that of the last
// save, for a field that left the board since.
type question struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Required bool   `json:"required"`
}

type form struct {
	ID        string     `json:"id"`
	Version   int        `json:"version"`
	Title     string     `json:"title"`
	Intro     string     `json:"intro"`
	Thanks    string     `json:"thanks"`
	Questions []question `json:"questions"`

	installation, team, author string
	// lang is the language of whoever made it, and of its cards.
	lang string
}

func problem(field, en, fr string) officeext.Problem {
	return officeext.Problem{Field: field, Message: officeext.Text{"en": en, "fr": fr}}
}

func tooLong(field, en, fr string, n, limit int) officeext.Problem {
	return problem(field,
		fmt.Sprintf("%s is %d characters; the limit is %d. Take off %d.", en, n, limit, n-limit),
		fmt.Sprintf("%s fait %d caractères ; la limite est %d. Retirez-en %d.", fr, n, limit, n-limit))
}

// readForm checks what somebody typed. was is the form as it is kept, whose
// questions may be of fields that left the board.
func readForm(raw string, fields []field, was form) (form, error) {
	var f form
	if json.Unmarshal([]byte(raw), &f) != nil {
		return f, errors.New("the form is not one of the page Forms")
	}
	f.Title, f.Intro, f.Thanks = oneLine(f.Title, len(f.Title)+1), clean(f.Intro), clean(f.Thanks)
	if f.Title == "" {
		return f, problem("title", "Give the form a title.", "Donnez un titre au formulaire.")
	}
	for _, t := range []struct {
		field, en, fr, text string
		limit               int
	}{
		{"title", "The title", "Le titre", f.Title, maxTitle},
		{"intro", "The introduction", "L'introduction", f.Intro, maxIntro},
		{"thanks", "The thank-you message", "Le remerciement", f.Thanks, maxThanks},
	} {
		if n := utf8.RuneCountInString(t.text); n > t.limit {
			return f, tooLong(t.field, t.en, t.fr, n, t.limit)
		}
	}
	if n := len(f.Questions); n > maxQuestions {
		return f, problem("questions",
			fmt.Sprintf("The form has %d questions; the limit is %d. Remove %d.", n, maxQuestions, n-maxQuestions),
			fmt.Sprintf("Le formulaire a %d questions ; la limite est %d. Retirez-en %d.", n, maxQuestions, n-maxQuestions))
	}
	for i, q := range f.Questions {
		if slices.ContainsFunc(f.Questions[:i], func(o question) bool { return o.Key == q.Key }) {
			return f, errors.New("a question is there twice")
		}
		if on, ok := fieldByKey(fields, q.Key); ok {
			f.Questions[i].Label = on.Label
			continue
		}
		j := slices.IndexFunc(was.Questions, func(o question) bool { return o.Key == q.Key })
		if j < 0 {
			return f, problem("questions",
				"One of these questions is no longer a field of the board. Open the form again to see the fields there are.",
				"Une de ces questions n'est plus un champ du tableau. Rouvrez le formulaire pour voir les champs qui existent.")
		}
		f.Questions[i].Label = was.Questions[j].Label
	}
	return f, nil
}

// asked are the form's questions whose field is on the board, as it is now; gone
// are the labels of the others.
func (f form) asked(fields []field) (now []field, required []bool, gone []string) {
	for _, q := range f.Questions {
		if on, ok := fieldByKey(fields, q.Key); ok {
			now, required = append(now, on), append(required, q.Required)
		} else {
			gone = append(gone, q.Label)
		}
	}
	return now, required, gone
}
