package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"net/url"
	"slices"
	"strings"
)

//go:embed page.html
var pageHTML string

//go:embed page.css
var pageCSS string

//go:embed page.js
var pageJS string

var pageTemplates = template.Must(template.New("page").Parse(pageHTML))

// manyChoices is where a list to open is shorter than one to read.
const manyChoices = 7

type optionView struct {
	ID, Value, Label string
	On               bool
}

// questionView is a question as it is drawn.
type questionView struct {
	W                               words
	ID, Name, Label, Hint, Error    string
	Kind, Value, Mode, Autocomplete string
	Max                             int
	Required, Focus, AsLines        bool
	Options                         []optionView
}

// Group says that several inputs answer the question.
func (q questionView) Group() bool {
	return q.Kind == kindMultiChoice || q.Kind == kindChoice && len(q.Options) < manyChoices
}

// Says are the ids of what a screen reader reads after the label.
func (q questionView) Says() string {
	var ids []string
	if q.Hint != "" {
		ids = append(ids, q.ID+"-hint")
	}
	if q.Error != "" {
		ids = append(ids, q.ID+"-error")
	}
	return strings.Join(ids, " ")
}

func viewOf(f field, required bool, typed []string, w words) questionView {
	name := inputField + f.Key
	q := questionView{W: w, ID: name, Name: name, Label: f.Label, Kind: f.Kind, Required: required}
	if len(typed) > 0 {
		q.Value = typed[0]
	}
	switch f.Kind {
	case kindText:
		q.Hint, q.Max, q.AsLines = fmt.Sprintf(w.TextHint, maxText), maxText, true
	case kindNumber:
		q.Hint, q.Mode = w.NumberHint, "decimal"
	case kindMultiChoice:
		q.Hint = w.ListHint
	}
	for i, c := range f.Choices {
		q.Options = append(q.Options, optionView{fmt.Sprintf("%s-%d", name, i), c.Key, c.Label, slices.Contains(typed, c.Key)})
	}
	return q
}

func emailView(typed string, w words) questionView {
	return questionView{W: w, ID: inputEmail, Name: inputEmail, Label: w.Email, Hint: w.EmailHint, Kind: kindEmail, Value: typed, Mode: "email", Autocomplete: "email", Required: true}
}

// pageView is the public page in one of its states: a form, or a sentence.
type pageView struct {
	W     words
	Title string
	// Brand is empty when nobody knows whose the page is.
	Org  string
	Logo template.URL
	// Lang is that of the author's words.
	Lang                 string
	Heading, Text, Intro string
	Again                string

	Form      bool
	Questions []questionView
	Problem   string
	Token     string
	// Focus is where a page that says a problem and has no wrong question starts.
	Focus bool

	Nonce string
	CSS   template.CSS
	JS    template.JS
}

func (p pageView) Privacy() string {
	if p.Org == "" {
		return p.W.PrivacyNoName
	}
	return fmt.Sprintf(p.W.Privacy, p.Org)
}

// WithErrors are the questions to correct.
func (p pageView) WithErrors() []questionView {
	return slices.DeleteFunc(slices.Clone(p.Questions), func(q questionView) bool { return q.Error == "" })
}

// drawing is what to draw a form with; typed is nil the first time.
type drawing struct {
	form     form
	fields   []field
	required []bool
	org      string
	logo     template.URL
	typed    url.Values
	wrong    map[string]string
	problem  string
	token    string
	w        words
}

func (d drawing) view() pageView {
	p := pageView{W: d.w, Title: d.form.Title, Org: d.org, Logo: d.logo, Lang: d.form.lang, Heading: d.form.Title, Intro: d.form.Intro, Form: true, Problem: d.problem, Token: d.token}
	for i, f := range d.fields {
		p.Questions = append(p.Questions, viewOf(f, d.required[i], d.typed[inputField+f.Key], d.w))
	}
	p.Questions = append(p.Questions, emailView(d.typed.Get(inputEmail), d.w))
	for i, q := range p.Questions {
		p.Questions[i].Error = d.wrong[q.Name]
	}
	if n := len(d.wrong); n > 0 {
		p.Problem = d.w.CorrectOne
		if n > 1 {
			p.Problem = fmt.Sprintf(d.w.Correct, n)
		}
		i := slices.IndexFunc(p.Questions, func(q questionView) bool { return q.Error != "" })
		p.Questions[i].Focus = true
	}
	if p.Problem != "" {
		p.Title = d.w.ErrorTitle + " – " + p.Title
		p.Focus = len(d.wrong) == 0
	}
	return p
}

func sentView(f form, org string, logo template.URL, again string, w words) pageView {
	p := pageView{W: w, Title: w.SentTitle, Org: org, Logo: logo, Lang: f.lang, Heading: w.SentTitle, Text: f.Thanks, Again: again, Focus: true}
	if p.Text == "" {
		p.Lang, p.Text = w.Lang, w.Thanks
	}
	return p
}

func messageView(title, text, org string, logo template.URL, w words) pageView {
	return pageView{W: w, Title: title, Org: org, Logo: logo, Lang: w.Lang, Heading: title, Text: text}
}

// draw runs one template: "page" is the whole document, "body" what is in it,
// and "question" one question, the last two for the preview.
func draw(name string, v any) (string, error) {
	var out bytes.Buffer
	if err := pageTemplates.ExecuteTemplate(&out, name, v); err != nil {
		return "", fmt.Errorf("draw the page: %w", err)
	}
	return out.String(), nil
}
