package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	officeext "github.com/cto-up/office-ext-go"
)

// What a form holds at most, in characters. The page Forms reads them with
// the form.
const (
	maxTitle     = 100
	maxIntro     = 1000
	maxThanks    = 500
	maxQuestions = 100
	// maxForm is all of it, in bytes of JSON: its page stays light, and Office
	// takes it in one command.
	maxForm = 50_000
	// maxForms is for one team.
	maxForms = 100
)

type form struct {
	ID        string     `json:"id"`
	Version   int        `json:"version"`
	Title     string     `json:"title"`
	Intro     string     `json:"intro"`
	Thanks    string     `json:"thanks"`
	Questions []question `json:"questions"`
	settings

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

// change is what somebody did to a form since they last had it: only that, so
// that what another person did meanwhile stays.
type change struct {
	ID     string  `json:"id"`
	Title  *string `json:"title"`
	Intro  *string `json:"intro"`
	Thanks *string `json:"thanks"`
	// Questions hold their id and what changed in them, or all of a new one.
	Questions []json.RawMessage `json:"questions"`
	Removed   []string          `json:"removed"`
	// Order is empty when nothing was added or moved.
	Order []string `json:"order"`
	// raw is all of it, with the settings that changed.
	raw []byte
}

func readChange(raw string) (c change, err error) {
	if json.Unmarshal([]byte(raw), &c) != nil {
		return c, errNotOurs
	}
	c.raw = []byte(raw)
	return c, nil
}

func (c change) apply(f form) (form, error) {
	f.Questions = slices.Clone(f.Questions)
	for to, text := range map[*string]*string{&f.Title: c.Title, &f.Intro: c.Intro, &f.Thanks: c.Thanks} {
		if text != nil {
			*to = *text
		}
	}
	if f.ClosesAt != nil {
		at := *f.ClosesAt
		f.ClosesAt = &at
	}
	f.Teams, f.Sites = slices.Clone(f.Teams), slices.Clone(f.Sites)
	if c.raw != nil && json.Unmarshal(c.raw, &f.settings) != nil {
		return f, errNotOurs
	}
	for _, raw := range c.Questions {
		var q question
		if json.Unmarshal(raw, &q) != nil {
			return f, errNotOurs
		}
		i := slices.IndexFunc(f.Questions, func(o question) bool { return o.ID == q.ID })
		if i >= 0 {
			old := f.Questions[i]
			old.Choices, old.Rows, old.Accept = slices.Clone(old.Choices), slices.Clone(old.Rows), slices.Clone(old.Accept)
			if q.Show != nil {
				old.Show = nil
			}
			if json.Unmarshal(raw, &old) != nil {
				return f, errNotOurs
			}
			f.Questions[i] = old
		} else if q.Kind != "" {
			f.Questions = append(f.Questions, q)
		} // Else somebody removed the question meanwhile.
	}
	f.Questions = arrange(f.Questions, c.Order)
	f.Questions = slices.DeleteFunc(f.Questions, func(q question) bool { return slices.Contains(c.Removed, q.ID) })
	withoutLostRules(f.Questions)
	return f, nil
}

// arrange puts the questions in order. One that order does not name, added by
// somebody else, stays after the one it followed.
func arrange(all []question, order []string) []question {
	if len(order) == 0 {
		return all
	}
	at := func(list []question, id string) int {
		return slices.IndexFunc(list, func(q question) bool { return q.ID == id })
	}
	var out []question
	for _, id := range order {
		if i := at(all, id); i >= 0 && at(out, id) < 0 {
			out = append(out, all[i])
		}
	}
	for i, q := range all {
		if at(out, q.ID) >= 0 {
			continue
		}
		after := 0
		if i > 0 {
			after = at(out, all[i-1].ID) + 1
		}
		out = slices.Insert(out, after, q)
	}
	return out
}

// check says what is over a limit. was is the form as it is kept, whose
// questions may be of fields that left the board.
func (f *form) check(fields []field, was form) error {
	f.Title, f.Intro, f.Thanks = flat(f.Title), visible(f.Intro), visible(f.Thanks)
	for _, t := range []struct {
		field, en, fr, text string
		limit               int
	}{
		{"title", "The title", "Le titre", f.Title, maxTitle},
		{"intro", "The introduction", "L'introduction", f.Intro, maxIntro},
		{"thanks", "The thank-you message", "Le remerciement", f.Thanks, maxThanks},
	} {
		if n := utf8.RuneCountInString(t.text); n > t.limit {
			return tooLong(t.field, t.en, t.fr, n, t.limit)
		}
	}
	if n := len(f.Questions); n > maxQuestions {
		return problem("questions",
			fmt.Sprintf("The form has %d questions; the limit is %d. Remove %d.", n, maxQuestions, n-maxQuestions),
			fmt.Sprintf("Le formulaire a %d questions ; la limite est %d. Retirez-en %d.", n, maxQuestions, n-maxQuestions))
	}
	files := 0
	for i := range f.Questions {
		q := &f.Questions[i]
		if slices.ContainsFunc(f.Questions[:i], func(o question) bool { return o.ID == q.ID }) {
			return errNotOurs
		}
		if err := q.check(i); err != nil {
			return err
		}
		if err := q.checkCondition(i, f.Questions[:i]); err != nil {
			return err
		}
		files += q.files()
		if q.Kind == askField {
			if err := q.checkField(fields, was, f.Questions[:i]); err != nil {
				return err
			}
		}
	}
	if files > maxFiles {
		return problem("questions",
			fmt.Sprintf("All the questions together take %d files; the limit for one answer is %d. Take off %d.", files, maxFiles, files-maxFiles),
			fmt.Sprintf("Les questions prennent ensemble %d fichiers ; la limite pour une réponse est %d. Retirez-en %d.", files, maxFiles, files-maxFiles))
	}
	if err := f.checkSettings(files); err != nil {
		return err
	}
	raw, err := json.Marshal(f.Questions)
	if err != nil {
		return err
	}
	if n := len(raw) + len(f.Title) + len(f.Intro) + len(f.Thanks); n > maxForm {
		return problem("questions",
			fmt.Sprintf("The form is %d KB in all; the limit is %d KB. Shorten or remove some choices, or make a second form.", (n+999)/1000, maxForm/1000),
			fmt.Sprintf("Le formulaire fait %d Ko en tout ; la limite est %d Ko. Raccourcissez ou retirez des choix, ou faites un second formulaire.", (n+999)/1000, maxForm/1000))
	}
	return nil
}

func (q *question) checkField(fields []field, was form, before []question) error {
	same := func(o question) bool { return o.Kind == askField && o.Field == q.Field }
	if slices.ContainsFunc(before, same) {
		return problem("questions",
			fmt.Sprintf("The field “%s” is asked twice. Remove one of the two questions.", q.name()),
			fmt.Sprintf("Le champ « %s » est demandé deux fois. Retirez une des deux questions.", q.name()))
	}
	if on, ok := fieldByKey(fields, q.Field); ok {
		q.FieldLabel = on.Label
		return nil
	}
	i := slices.IndexFunc(was.Questions, same)
	if i < 0 {
		return problem("questions",
			"One of these questions is no longer a field of the board. Pick another kind for it.",
			"Une de ces questions n'est plus un champ du tableau. Choisissez un autre type.")
	}
	q.FieldLabel = was.Questions[i].FieldLabel
	return nil
}

// titled is the form's title where one is needed.
func (f form) titled() string {
	if t := strings.TrimSpace(f.Title); t != "" {
		return t
	}
	return wordsIn(f.lang).Untitled
}
