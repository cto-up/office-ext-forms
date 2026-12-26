package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

//go:embed page.html
var pageHTML string

//go:embed page.css
var pageCSS string

//go:embed page.js
var pageJS string

var pageTemplates = template.Must(template.New("page").Parse(pageHTML))

// manyChoices is where a list to open is shorter than one to read, for a field
// of the board, whose author did not say which.
const manyChoices = 7

type optionView struct {
	ID, Value, Label string
	On               bool
}

// rowView is a line of a grid, or something to rank.
type rowView struct {
	ID, Label string
	Options   []optionView
}

// questionView is a question as it is drawn.
type questionView struct {
	W words
	// Lang is the author's, when it is not that of the page.
	Lang                         string
	ID, Label, Help, Hint, Error string
	As, Value                    string
	Type, Mode, Autocomplete     string
	Low, High                    string
	Max                          int
	// Files are those that were sent, and are to pick again where no script runs.
	Files         bool
	Accept, Kinds string
	// Show is when it is asked, for the page's script.
	Show            string
	Required, Focus bool
	Options         []optionView
	Rows            []rowView
}

// Group says that several inputs answer the question.
func (q questionView) Group() bool {
	return slices.Contains([]string{askChoice, askChoices, askScale, askRanking, askGrid}, q.As)
}

// First is the id of the input to go to.
func (q questionView) First() string {
	switch {
	case q.As == askGrid:
		return q.Rows[0].Options[0].ID
	case q.As == askRanking:
		return q.Rows[0].ID
	case q.Group():
		return q.Options[0].ID
	}
	return q.ID
}

// Says are the ids of what a screen reader reads after the label.
func (q questionView) Says() string {
	var ids []string
	for _, about := range [][2]string{{q.Help, "-help"}, {q.Hint, "-hint"}, {q.Error, "-error"}} {
		if about[0] != "" {
			ids = append(ids, q.ID+about[1])
		}
	}
	if q.Max > 0 {
		ids = append(ids, q.ID+"-over")
	}
	return strings.Join(ids, " ")
}

func viewOf(a ask, typed url.Values, lang string, w words) questionView {
	q := questionView{W: w, ID: a.input, Label: a.Label, Help: a.Help, As: a.as, Value: typed.Get(a.input), Low: a.Low, High: a.High, Required: a.Required, Type: "text"}
	if !a.ours && lang != w.Lang {
		q.Lang = lang
	}
	if a.Show != nil {
		show, _ := json.Marshal(a.Show) // texts
		q.Show = string(show)
	}
	switch a.as {
	case askShort:
		q.Max = a.most
	case askLong:
		if q.Max = a.most; a.most <= maxText {
			q.Hint = fmt.Sprintf(w.TextHint, a.most)
		}
	case askEmail:
		q.Type, q.Mode, q.Autocomplete = "email", "email", "email"
		if !a.Reply {
			q.Autocomplete = "off"
		}
	case askPhone:
		q.Type, q.Mode, q.Autocomplete = "tel", "tel", "tel"
	case askLink:
		// Not of type url: it refuses an address without https://.
		q.Mode, q.Autocomplete = "url", "url"
	case askNumber:
		q.Mode = "decimal"
		if q.Hint = w.between(a.Min, a.Max); q.Hint == "" {
			q.Hint = w.NumberHint
		}
	case askFile:
		q.Max, q.Hint, q.Accept, q.Kinds, q.Files = a.most, w.fileHint(a), endsOf(a.Accept), w.kindsOf(a.Accept), len(a.sent) > 0
	case askDate, askTime:
		q.Type = a.as
	case askChoice:
		if a.on.Key != "" && len(a.Choices) >= manyChoices {
			q.As = askList
		}
	case askChoices:
		if q.Hint = w.ListHint; a.most < len(a.Choices) {
			q.Hint = fmt.Sprintf(w.MostHint, a.most)
		}
	case askScale:
		low, high := a.scale()
		for n := low; n <= high; n++ {
			at := strconv.Itoa(n)
			q.Options = append(q.Options, optionView{a.input + "-" + at, at, at, q.Value == at})
		}
	case askRanking:
		q.Hint = w.RankingHint
		for _, c := range a.Choices {
			r := rowView{ID: a.input + "-" + c.Key, Label: c.Label}
			for n := range a.Choices {
				at := strconv.Itoa(n + 1)
				r.Options = append(r.Options, optionView{Value: at, Label: at, On: typed.Get(r.ID) == at})
			}
			q.Rows = append(q.Rows, r)
		}
	case askGrid:
		q.Hint = w.GridHint
		for _, line := range a.Rows {
			r := rowView{ID: a.input + "-" + line.Key, Label: line.Label}
			for _, c := range a.Choices {
				r.Options = append(r.Options, optionView{r.ID + "-" + c.Key, c.Key, c.Label, typed.Get(r.ID) == c.Key})
			}
			q.Rows = append(q.Rows, r)
		}
	}
	if slices.Contains([]string{askChoice, askChoices, askList}, a.as) {
		for _, c := range a.Choices {
			q.Options = append(q.Options, optionView{a.input + "-" + c.Key, c.Key, c.Label, slices.Contains(typed[a.input], c.Key)})
		}
	}
	return q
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
	// Ask says whom to ask, on a form that is closed.
	Ask   string
	Again string

	Form      bool
	Questions []questionView
	Problem   string
	Token     string
	// Focus is where a page that says a problem and has no wrong question starts,
	// and Start one that begins at its title.
	Focus, Start bool
	// Action is where the form goes, and Later whether it can wait for later:
	// under the link of Saved, once there is one.
	Action string
	Later  bool
	Saved  *linkView
	Notice string
	// Request is what the page of a private link says of one.
	Request *requestView

	// Promise is who sees the answers, and Inside where members answer in Office.
	Promise   string
	Anonymous bool
	Inside    string
	// Frame is of a page in another site.
	Frame   *frame
	FrameJS template.JS

	Nonce string
	CSS   template.CSS
	JS    template.JS
}

// linkView is a private link, to copy.
type linkView struct {
	W              words
	Address, About string
	Token          string
	Focus          bool
}

func (p pageView) Privacy() string {
	if p.Org == "" {
		return p.W.PrivacyNoName
	}
	return fmt.Sprintf(p.W.Privacy, p.Org)
}

// Size is what one file may weigh, and Megabytes the same to read.
func (pageView) Size() int { return maxFile }

func (p pageView) Megabytes() string { return p.W.size(maxFile) }

// WithErrors are the questions to correct.
func (p pageView) WithErrors() []questionView {
	return slices.DeleteFunc(slices.Clone(p.Questions), func(q questionView) bool { return q.Error == "" })
}

// drawing is what to draw a form with; typed is nil the first time.
type drawing struct {
	form    form
	asks    []ask
	org     string
	logo    template.URL
	typed   url.Values
	wrong   map[string]string
	problem string
	token   string
	w       words

	action, notice, promise string
	later                   bool
	saved                   *linkView
}

func (d drawing) view() pageView {
	title := strings.TrimSpace(d.form.Title)
	if title == "" {
		title = d.w.Untitled
	}
	p := pageView{W: d.w, Title: title, Org: d.org, Logo: d.logo, Lang: d.form.lang, Heading: title, Intro: strings.TrimSpace(d.form.Intro), Form: true, Problem: d.problem, Token: d.token,
		Action: d.action, Later: d.later, Saved: d.saved, Notice: d.notice, Promise: d.promise, Anonymous: d.form.Anonymous}
	for _, a := range d.asks {
		q := viewOf(a, d.typed, d.form.lang, d.w)
		q.Error = d.wrong[a.input]
		p.Questions = append(p.Questions, q)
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
	p := pageView{W: w, Title: w.SentTitle, Org: org, Logo: logo, Lang: f.lang, Heading: w.SentTitle, Text: strings.TrimSpace(f.Thanks), Again: again, Start: true}
	if p.Text == "" {
		p.Lang, p.Text = w.Lang, w.Thanks
	}
	return p
}

func messageView(title, text, org string, logo template.URL, w words) pageView {
	return pageView{W: w, Title: title, Org: org, Logo: logo, Lang: w.Lang, Heading: title, Text: text}
}

// draw runs one template: "page" is the whole document, and "body" what is in
// it, for an author who tries the form.
func draw(name string, v any) (string, error) {
	var out bytes.Buffer
	if err := pageTemplates.ExecuteTemplate(&out, name, v); err != nil {
		return "", fmt.Errorf("draw the page: %w", err)
	}
	return out.String(), nil
}
