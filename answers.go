package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	officeext "github.com/cto-up/office-ext-go"
)

const (
	// maxSummed is how many answers a summary adds up, and an export has: the
	// latest ones.
	maxSummed = 10_000
	// atOnceRead is how many answers a page of them has. Office finds their
	// cards by address, 20 in one call.
	atOnceRead  = 20
	viewSummary = "summary"
	noCut       = 1 << 20
)

// asked is the input of the commands on answers.
type asked struct {
	ID, Email, View, Before, Format string
}

func readAsked(run officeext.Run) (a asked, before int64, err error) {
	if err := json.Unmarshal(run.Input, &a); err != nil {
		return a, 0, err
	}
	if a.Before != "" {
		if before, err = strconv.ParseInt(a.Before, 10, 64); err != nil || before < 1 {
			return a, 0, errNotOurs
		}
	}
	a.Email = strings.TrimSpace(a.Email)
	if n := utf8.RuneCountInString(a.Email); n > maxAddress {
		return a, 0, tooLong("email", "This address", "Cette adresse", n, maxAddress)
	}
	if a.Email != "" && !isEmail(a.Email) {
		return a, 0, problem("email", english.EmailWrong, french.EmailWrong)
	}
	return a, before, nil
}

type column struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Done bool   `json:"done"`
}

// columnsOf are those of a board, by id, as the one who asks sees it.
func columnsOf(ctx context.Context, run officeext.Run, team string) (map[string]column, error) {
	var board struct {
		Columns []column `json:"columns"`
	}
	err := run.AsPerson.Call(ctx, "office_list_board_columns", map[string]string{"board": team}, &board)
	out := map[string]column{}
	for _, c := range board.Columns {
		out[c.ID] = c
	}
	return out, err
}

// readable is a form whose answers the one who asks may read. Office runs a
// command of the page for members of its team only. Anybody else, an AI agent
// first, reads the answers if Office shows them the board.
func (s *service) readable(ctx context.Context, in officeext.Installation, run officeext.Run, id string) (form, error) {
	if run.TeamID != "" {
		f, err := s.db.form(ctx, in.ID, run.TeamID, id)
		return f, explained(err)
	}
	f, err := s.formAt(ctx, link{in: in, id: id})
	if err != nil {
		return f, explained(err)
	}
	if _, err := columnsOf(ctx, run, f.team); slices.Contains(shut, codeOf(err)) || codeOf(err) == "pass_not_allowed" {
		s.log.Info("a form was not shown to somebody who may not read its board", "office", codeOf(err))
		return form{}, noForm
	} else if err != nil {
		return form{}, err
	}
	return f, nil
}

// size is how much of the answers an attempt gives: how many, and how long
// their texts are at most.
type size struct{ items, text int }

// give sets the first of the sizes that the one who asks can get: 256 KB for the
// page Forms, 16 KB for an AI agent.
func give(run officeext.Run, sizes []size, data func(size) any) error {
	var err error
	for _, at := range sizes {
		if err = run.SetData(data(at)); !errors.Is(err, officeext.ErrDataTooLarge) {
			return err
		}
	}
	return err
}

// cut shortens a text, and notes it in did.
func cut(s string, limit int, did *bool) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	*did = true
	return string([]rune(s)[:limit-1]) + "…"
}

type formRef struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// summed is the summary of a form's answers.
type summed struct {
	Form   formRef `json:"form"`
	Counts counts  `json:"counts"`
	// Summed is how many answers the questions add up: at most maxSummed.
	Summed    int     `json:"summed"`
	Questions []block `json:"questions"`
	Anonymous bool    `json:"anonymous,omitempty"`
	// Shortened says that some words or choices are left out, for their size.
	Shortened bool `json:"shortened,omitempty"`
}

func (s summed) at(z size) summed {
	short := func(label string) string { return cut(label, z.text, &s.Shortened) }
	few := func(n int) int {
		s.Shortened = s.Shortened || n > z.items
		return min(n, z.items)
	}
	counted := func(all []count) (out []count) {
		for _, c := range all[:few(len(all))] {
			c.Label = short(c.Label)
			out = append(out, c)
		}
		return out
	}
	questions := s.Questions
	s.Questions = make([]block, 0, len(questions))
	for _, b := range questions {
		b.Label, b.Counts = short(b.Label), counted(b.Counts)
		lines := b.Lines
		b.Lines = nil
		for _, l := range lines[:few(len(lines))] {
			b.Lines = append(b.Lines, line{short(l.Label), l.Answered, counted(l.Counts)})
		}
		if b.Quoted != nil {
			texts := []string{}
			for _, t := range b.Quoted.Texts[:few(len(b.Quoted.Texts))] {
				texts = append(texts, short(t))
			}
			b.Quoted = &latest{texts}
		}
		s.Questions = append(s.Questions, b)
	}
	return s
}

func (s *service) answers(ctx context.Context, in officeext.Installation, run officeext.Run) (string, error) {
	a, before, err := readAsked(run)
	if err != nil {
		return "", err
	}
	// The page finds a person in all the forms of its team.
	f := form{team: run.TeamID}
	if a.ID != "" || run.TeamID == "" || a.Email == "" {
		if f, err = s.readable(ctx, in, run, a.ID); err != nil {
			return "", err
		}
	}
	w := which{installation: in.ID, team: f.team, form: f.ID, email: a.Email, before: before}
	if a.View == viewSummary && f.ID != "" {
		return s.summarize(ctx, run, f, w)
	}
	return s.readAnswers(ctx, in, run, f, w)
}

// which are the answers of f to read.
func (s *store) which(ctx context.Context, f form, w which) (which, counts, error) {
	if f.Anonymous {
		if err := s.readTogether(ctx, f); err != nil {
			return w, counts{}, err
		}
	}
	c, err := s.counts(ctx, f)
	w.none = f.Anonymous && c.Kept < group
	return w, c, err
}

// summaries are the sizes of a summary, from all of it to what an agent can get.
var summaries = []size{{maxChoices, noCut}, {maxChoices, 200}, {10, 100}, {4, 40}, {0, 10}}

// sum adds up the answers of f, for who may read them.
func (s *service) sum(ctx context.Context, f form, w which) (*summed, error) {
	out := &summed{Form: formRef{f.ID, f.titled()}, Anonymous: f.Anonymous}
	var all tallies
	w.most = maxSummed
	var err error
	if w, out.Counts, err = s.db.which(ctx, f, w); err != nil {
		return nil, err
	}
	err = s.db.said(ctx, w, func(x said) bool {
		out.Summed++
		all.add(x.answer)
		return true
	})
	if err != nil {
		return nil, err
	}
	// Without Office, the questions have the words of the answers.
	p, _ := s.placeOf(ctx, f.installation, f.team)
	out.Questions = all.blocks(f, f.asks(p.fields, wordsIn(f.lang)))
	if out.Counts.Few {
		out.Questions = []block{}
	}
	return out, nil
}

func (s *service) summarize(ctx context.Context, run officeext.Run, f form, w which) (string, error) {
	out, err := s.sum(ctx, f, w)
	if err != nil {
		return "", err
	}
	says := officeext.Text{
		"en": fmt.Sprintf("Answers to “%s”: %d.", oneLine(f.titled(), maxTitle), out.Counts.Answers),
		"fr": fmt.Sprintf("Réponses à « %s » : %d.", oneLine(f.titled(), maxTitle), out.Counts.Answers),
	}
	if out.Counts.Few {
		says = tooFew(f).Message
	}
	return says.In(run.Locale), give(run, summaries, func(z size) any { return out.at(z) })
}

// answered is one answer. What its sender wrote is in Quoted.
type answered struct {
	ID     string    `json:"id"`
	At     time.Time `json:"at,omitzero"`
	Form   formRef   `json:"form"`
	Card   *onBoard  `json:"card,omitempty"`
	Quoted wrote     `json:"quoted"`
}

type wrote struct {
	Email  string  `json:"email"`
	Name   string  `json:"name,omitempty"`
	Values []shown `json:"values"`
}

// onBoard is where the card of an answer is. State is empty when Office does not
// say it.
type onBoard struct {
	URL   string `json:"url"`
	State string `json:"state,omitempty"`
	Done  bool   `json:"done,omitempty"`
	// Gone says that the board no longer has it.
	Gone bool `json:"gone,omitempty"`
}

func cardURL(in officeext.Installation, id string) string { return in.OfficeURL + "/i/" + id }

type someAnswers struct {
	Answers []answered `json:"answers"`
	// Total is how many there are of the address asked for.
	Total int `json:"total,omitempty"`
	// Next is the before of the next ones, empty at the end.
	Next      string `json:"next,omitempty"`
	Shortened bool   `json:"shortened,omitempty"`
}

func (s *service) readAnswers(ctx context.Context, in officeext.Installation, run officeext.Run, f form, w which) (string, error) {
	var found []said
	w.most = atOnceRead + 1
	if f.Anonymous {
		var err error
		if w, _, err = s.db.which(ctx, f, w); err != nil {
			return "", err
		}
	}
	if err := s.db.said(ctx, w, func(x said) bool {
		found = append(found, x)
		return true
	}); err != nil {
		return "", err
	}
	total := 0
	if w.email != "" {
		var err error
		if total, err = s.db.saidBy(ctx, w); err != nil {
			return "", err
		}
	}
	cards := s.cardsOf(ctx, in, run, w.team, found[:min(len(found), atOnceRead)])
	return saidDone.In(run.Locale), give(run, []size{{atOnceRead, noCut}, {5, noCut}, {1, noCut}, {1, 300}, {1, 40}, {1, 10}}, func(z size) any {
		out := someAnswers{Answers: []answered{}, Total: total}
		for i, x := range found {
			if i == z.items {
				out.Next = strconv.FormatInt(found[i-1].id, 10)
				break
			}
			short := func(text string) string { return cut(text, z.text, &out.Shortened) }
			one := answered{ID: strconv.FormatInt(x.id, 10), Form: formRef{x.form, short(x.title)}, Card: cards[x.card], Quoted: wrote{Email: x.answer.Email, Name: short(x.answer.Name), Values: []shown{}}}
			if !f.Anonymous {
				one.At = x.at.UTC().Truncate(time.Second)
			}
			for _, v := range x.answer.Values {
				one.Quoted.Values = append(one.Quoted.Values, shown{short(v.Label), short(v.Shown)})
			}
			out.Answers = append(out.Answers, one)
		}
		return out
	})
}

// stateWords name a column that nobody renamed.
var stateWords = map[string]officeext.Text{
	"TODO":        {"en": "To do", "fr": "À faire"},
	"IN_PROGRESS": {"en": "In progress", "fr": "En cours"},
	"REVIEW":      {"en": "In review", "fr": "En revue"},
	"DONE":        {"en": "Done", "fr": "Fait"},
}

// cardsOf says where the cards of these answers are, in three calls to Office. If
// Office does not answer, they are there without their state.
func (s *service) cardsOf(ctx context.Context, in officeext.Installation, run officeext.Run, team string, found []said) map[string]*onBoard {
	out, from := map[string]*onBoard{}, map[string][]string{}
	for _, x := range found {
		if x.card != "" {
			out[x.card] = &onBoard{URL: cardURL(in, x.card)}
			field, who := fieldFrom, x.answer.Email
			if x.answer.Person != "" {
				field, who = fieldPerson, x.answer.Person
			}
			if !slices.Contains(from[field], who) {
				from[field] = append(from[field], who)
			}
		}
	}
	if len(out) == 0 {
		return out
	}
	type onList struct {
		ID       string `json:"id"`
		ColumnID string `json:"columnId"`
		Status   string `json:"status"`
	}
	var list struct {
		Items     []onList
		Truncated bool
	}
	columns, err := columnsOf(ctx, run, team)
	for field, who := range from {
		var some struct {
			Items     []onList `json:"items"`
			Truncated bool     `json:"truncated"`
		}
		if err == nil {
			err = run.AsPerson.Call(ctx, "office_list_items", map[string]any{"board": team, "fields": map[string]any{field: who}}, &some)
		}
		list.Items, list.Truncated = append(list.Items, some.Items...), list.Truncated || some.Truncated
	}
	if err != nil {
		s.log.Warn("the state of the cards was not read", "office", codeOf(err), "error", err)
		return out
	}
	for _, card := range out {
		card.Gone = !list.Truncated
	}
	for _, item := range list.Items {
		card, ok := out[item.ID]
		if !ok {
			continue
		}
		at := columns[item.ColumnID]
		card.Gone, card.Done, card.State = false, at.Done || item.Status == "DONE", at.Name
		if card.State == "" {
			card.State = stateWords[item.Status].In(run.Locale)
		}
	}
	return out
}

// listForAgent has the forms of every team whose board the one who asks reads.
func (s *service) listForAgent(ctx context.Context, in officeext.Installation, run officeext.Run) (string, error) {
	var boards struct {
		Boards []struct {
			TeamID string `json:"teamId"`
			Name   string `json:"name"`
		} `json:"boards"`
	}
	if err := run.AsPerson.Call(ctx, "office_list_boards", map[string]any{}, &boards); err != nil {
		return "", err
	}
	type one struct {
		formRef
		Team    string `json:"team"`
		Answers int    `json:"answers"`
		Closed  bool   `json:"closed,omitempty"`
	}
	all := []one{}
	for _, b := range boards.Boards {
		if b.TeamID == "" {
			continue // the private board has no form
		}
		forms, err := s.db.list(ctx, in.ID, b.TeamID)
		if err != nil {
			return "", err
		}
		for _, f := range forms {
			all = append(all, one{formRef{f.ID, f.titled()}, b.Name, f.Answers, f.closed(f.came, time.Now())})
		}
	}
	says := officeext.Text{"en": fmt.Sprintf("Forms: %d.", len(all)), "fr": fmt.Sprintf("Formulaires : %d.", len(all))}
	return says.In(run.Locale), give(run, []size{{items: 200}, {items: 80}, {items: 20}}, func(z size) any {
		return map[string]any{"forms": all[:min(z.items, len(all))], "notListed": max(0, len(all)-z.items)}
	})
}

func tooFew(f form) officeext.Problem {
	return problem("",
		fmt.Sprintf("“%s” is anonymous, and has fewer than %d answers to read. They show from the %dth on, so that nobody is recognized.", oneLine(f.titled(), maxTitle), group, group),
		fmt.Sprintf("« %s » est anonyme, et a moins de %d réponses à lire. Elles s'affichent à partir de la %de, pour que personne ne soit reconnu.", oneLine(f.titled(), maxTitle), group, group))
}

// erase forgets one person, in every form of a team.
func (s *service) erase(ctx context.Context, in officeext.Installation, run officeext.Run) (string, error) {
	a, _, err := readAsked(run)
	if err != nil {
		return "", err
	}
	if a.Email == "" || run.TeamID == "" {
		return "", errNotOurs
	}
	n, cards, err := s.db.erase(ctx, which{installation: in.ID, team: run.TeamID, email: a.Email})
	if err != nil {
		return "", err
	}
	urls := []string{}
	for _, id := range cards {
		urls = append(urls, cardURL(in, id))
	}
	return saidDeleted.In(run.Locale), run.SetData(map[string]any{"erased": n, "cards": urls})
}

// tellPage has the page Forms show an answer that makes no card, without making
// its sender wait. If it is not told, it shows it at the next visit.
func (s *service) tellPage(ctx context.Context, in officeext.Installation, team string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), loadLimit)
	go func() {
		defer cancel()
		_ = in.Office.PageChanged(ctx, officeext.PageChange{Page: page, TeamID: team})
	}()
}
