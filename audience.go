package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	officeext "github.com/cto-up/office-ext-go"
	"github.com/jackc/pgx/v5"
)

const (
	// answerPath is the page of a form for who answers it in Office.
	answerPath = "answer/"
	// maxToAnswer is how many forms the page offers to answer.
	maxToAnswer = 100
	// maxFind is how many characters are looked for, as Office sends them.
	maxFind = 200
)

func insideURL(in officeext.Installation, f form) string {
	return in.OfficeURL + "/x/ctoup_forms/" + page + "/" + answerPath + f.ID
}

// answerableWhere is a form that the members of some teams of $2 may answer: of
// one of them, for all members, or for one of them.
const answerableWhere = `installation_id = $1 AND (team_id = ANY ($2) OR audience = 'members' OR audience = 'teams' AND teams && $2)`

type toAnswer struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// answerable are the open forms made for the members of a team.
func (s *store) answerable(ctx context.Context, installation, team string) ([]toAnswer, error) {
	rows, err := s.pool.Query(ctx, sql(`SELECT `+formColumns+`, (SELECT count(*) FROM {prefix}_answers WHERE form_id = f.id AND NOT test) FROM {prefix}_forms f
		WHERE `+answerableWhere+` AND audience <> 'public' AND title <> '' ORDER BY lower(title), id LIMIT $3`), installation, []string{team}, maxToAnswer)
	if err != nil {
		return nil, fmt.Errorf("list the forms to answer: %w", err)
	}
	defer rows.Close()
	out := []toAnswer{}
	for rows.Next() {
		var n int
		f, err := scanForm(rows, &n)
		if err != nil {
			return nil, err
		}
		if !f.closed(n, time.Now()) {
			out = append(out, toAnswer{f.ID, f.Title})
		}
	}
	return out, rows.Err()
}

// plainSQL is a text without case or accents.
func plainSQL(of string) string {
	return `regexp_replace(normalize(lower(` + of + `), NFD), '[\u0300-\u036f]', '', 'g')`
}

// wordsToFind are the words Office asks for, each somewhere in a form.
func wordsToFind(text string) ([]string, error) {
	if n := utf8.RuneCountInString(text); n > maxFind {
		return nil, tooLong("text", "What you look for", "Ce que vous cherchez", n, maxFind)
	}
	return strings.Fields(text), nil
}

func (s *store) things(ctx context.Context, installation string, w words, q officeext.ThingQuery) ([]officeext.Thing, error) {
	found, err := wordsToFind(q.Text)
	if err != nil {
		return nil, err
	}
	most := officeext.MaxThingIDs
	if len(q.IDs) == 0 {
		if most = officeext.MaxThingsFound; len(found) == 0 {
			return nil, nil
		}
	}
	hasAll := func(in string) string {
		return `NOT EXISTS (SELECT 1 FROM unnest($4::text[]) w WHERE strpos(` + plainSQL(in) + `, ` + plainSQL("w") + `) = 0)`
	}
	rows, err := s.pool.Query(ctx, sql(`SELECT `+formColumns+`, (SELECT count(*) FROM {prefix}_answers WHERE form_id = f.id AND NOT test) FROM {prefix}_forms f
		WHERE `+answerableWhere+` AND (id = ANY ($3) OR cardinality($4::text[]) > 0 AND title <> '' AND `+hasAll(`f.title || ' ' || f.intro`)+`)
		ORDER BY `+hasAll("f.title")+` DESC, updated_at DESC, id LIMIT $5`), installation, q.Teams, q.IDs, found, most)
	if err != nil {
		return nil, fmt.Errorf("find forms: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (officeext.Thing, error) {
		var n int
		f, err := scanForm(row, &n)
		if err != nil {
			return officeext.Thing{}, err
		}
		t := officeext.Thing{ID: f.ID, Title: f.titled(), TeamID: f.team}
		if f.closed(n, time.Now()) {
			t.State = w.Shut
		}
		if !slices.Contains(q.Teams, t.TeamID) {
			t.TeamID = q.Teams[0]
		}
		return t, nil
	})
}

func (s *service) things(ctx context.Context, in officeext.Installation, run officeext.Run, q officeext.ThingQuery) ([]officeext.Thing, error) {
	if len(q.Teams) == 0 {
		return nil, nil
	}
	return s.db.things(ctx, in.ID, wordsIn(run.Locale), q)
}

// inside is a form for who answers it in Office, on the page Forms or in the
// meeting that has it.
func (s *service) inside(ctx context.Context, in officeext.Installation, run officeext.Run, id string) (opened, error) {
	o := opened{w: wordsIn(run.Locale)}
	guest := run.By.Kind == officeext.WriterGuest && run.MeetingID != ""
	if run.By.Kind != officeext.WriterPerson && !guest || run.By.ID == "" {
		return o, noForm
	}
	var err error
	if o.form, err = s.formAt(ctx, link{in: in, id: id}); err != nil {
		return o, explained(err)
	}
	if run.MeetingID != "" {
		at, err := s.db.inMeeting(ctx, in.ID, run.MeetingID)
		if err == nil && at.form != o.ID {
			err = errNoForm
		}
		if err == nil {
			err = o.inMeeting(run)
		}
		if err != nil {
			return o, explained(err)
		}
	} else if o.Audience == toPublic && o.team != run.TeamID {
		return o, noForm
	} else if !o.answeredBy(run.TeamID) {
		return o, problem("",
			"This form is for some teams only. If you are in one of them, pick it at the top of this page.",
			"Ce formulaire est réservé à certaines équipes. Si vous êtes dans l'une d'elles, choisissez-la en haut de cette page.")
	}
	if o.place, err = s.placeOf(ctx, in.ID, o.team); err != nil {
		return o, err
	}
	if !o.open {
		return o, problem("", english.Closed, french.Closed)
	}
	o.brand = s.brandOf(ctx, in)
	o.logo = previewLogo(o.brand)
	return o, nil
}

// toFill is the form of who runs a command, by the name Office gives them.
func (s *service) toFill(o opened, run officeext.Run) drawing {
	d := o.drawing()
	d.token = s.mark(o.ID, time.Now())
	if !o.Anonymous {
		d.promise = o.w.AsYou
		if run.Person.Name != "" {
			d.promise = fmt.Sprintf(o.w.As, run.Person.Name)
		}
	}
	// Office knows the address of a member: the form does not ask for it.
	if run.By.Kind == officeext.WriterPerson {
		d.asks = slices.DeleteFunc(d.asks, func(q ask) bool { return q.Reply })
	}
	return d
}

func (o opened) closedPage() pageView {
	p := messageView(o.w.ClosedTitle, "", o.Name, o.logo, o.w)
	p.Lang, p.Text, p.Ask = o.closedSays(o.w)
	return p
}

func (s *service) ask(ctx context.Context, in officeext.Installation, run officeext.Run, id string) (string, error) {
	o, err := s.inside(ctx, in, run, id)
	if err != nil {
		return "", err
	}
	out := tried{Edit: o.team == run.TeamID, Public: o.Audience == toPublic, Title: o.titled()}
	if out.Public {
		return saidDone.In(run.Locale), run.SetData(out)
	}
	if out.Page, err = s.pageInside(ctx, o, run); err != nil {
		return "", err
	}
	return saidDone.In(run.Locale), run.SetData(out)
}

// answerInside is an answer of a member, or of a guest in a meeting. Who they
// are comes from Office only.
func (s *service) answerInside(ctx context.Context, in officeext.Installation, run officeext.Run, input sentInside) (string, error) {
	o, err := s.inside(ctx, in, run, input.ID)
	if err != nil {
		return "", err
	}
	if o.Audience == toPublic && run.MeetingID == "" || input.typed.Get(inputToken) == "" {
		return "", errNotOurs
	}
	d := s.toFill(o, run)
	d.typed, d.token = input.typed, input.typed.Get(inputToken)
	var joined []string
	defer func() { s.forgetFiles(ctx, d.unused(joined)...) }()
	if err := s.pickedFiles(ctx, run, o.form, d.asks, d.typed, input.Files, o.w); err != nil {
		return "", err
	}
	var a answer
	if d.problem = o.turned(d.typed); d.problem == "" {
		a, d.wrong, d.problem = readAnswer(d.typed, d.asks, o.w)
	}
	if len(d.wrong) == 0 && d.problem == "" {
		v := visit{key: s.sign("answer", d.typed.Encode()), sender: s.sign("person", run.By.ID), inside: true}
		if !o.Anonymous {
			a.Name = run.Person.Name
			if run.By.Kind == officeext.WriterPerson {
				a.Person, a.Email = run.By.ID, run.Person.Email
			}
		}
		v.answer = a
		kept, err := s.keep(ctx, o.form, v)
		var over overError
		switch {
		case err == nil:
			if kept {
				joined = a.files
			}
			s.work()
			if kept && o.Destination == toAnswers && !o.Anonymous {
				s.tellPage(ctx, in, o.team)
			}
			thanks, err := draw("body", sentView(o.form, o.Name, o.logo, "", o.w))
			if err != nil {
				return "", err
			}
			return saidSent.In(run.Locale), run.SetData(tried{Page: thanks, Sent: true})
		case errors.Is(err, errClosed):
			page, err := draw("body", o.closedPage())
			if err != nil {
				return "", err
			}
			return saidDone.In(run.Locale), run.SetData(tried{Page: page})
		case errors.Is(err, errTurned):
			d.problem = o.w.Turned
		case errors.As(err, &over):
			d.problem = o.w.over(over)
		default:
			return "", err
		}
	}
	page, err := draw("body", d.view())
	if err != nil {
		return "", err
	}
	return saidDone.In(run.Locale), run.SetData(tried{Page: page})
}

// unused are the files that no answer has.
func (d drawing) unused(joined []string) (out []string) {
	for _, q := range d.asks {
		for _, f := range q.sent {
			if f.ID != "" && !slices.Contains(joined, f.ID) {
				out = append(out, f.ID)
			}
		}
	}
	return out
}

// turned says why an answer to a page that promised something else does not go.
func (o opened) turned(typed url.Values) string {
	if (typed.Get(inputSeen) == seenAnonymous) != o.Anonymous {
		return o.w.Turned
	}
	return ""
}

// over says which ceiling an answer met.
func (w words) over(o overError) string {
	says := map[string]string{refusedEmail: w.ByEmail, refusedNetwork: w.ByNetwork, refusedDay: w.ByDay, refusedPerson: w.ByYou}[o.reason]
	return fmt.Sprintf(says, o.most, w.in(o.wait))
}

// keep takes an answer. Who sends one to an anonymous form is counted in memory
// only, and the answer goes to the store without them.
func (s *service) keep(ctx context.Context, f form, v visit) (kept bool, err error) {
	if f.Anonymous {
		reason, who, most := refusedNetwork, v.network, maxFromNetwork
		if v.inside {
			reason, who, most = refusedPerson, v.sender, maxFromEmail
		}
		v.sender, v.network, v.draft, v.link = "", "", "", ""
		wait, giveBack := s.unnamed.take(f.installation+" "+who, most, time.Now())
		if wait > 0 {
			return false, overError{reason, most, wait}
		}
		defer func() {
			if !kept {
				giveBack()
			}
		}()
	}
	kept, err = s.db.take(ctx, f, v)
	var over overError
	if v.inside && errors.As(err, &over) && over.reason == refusedEmail {
		over.reason = refusedPerson
		err = over
	}
	return kept, err
}

// hourly counts what each one sent within an hour.
type hourly struct {
	mu   sync.Mutex
	sent map[string][]time.Time
}

// take says how long to wait, or counts one more; giveBack takes it off again.
func (h *hourly) take(who string, most int, now time.Time) (wait time.Duration, giveBack func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.sent == nil {
		h.sent = map[string][]time.Time{}
	}
	old := func(at time.Time) bool { return now.Sub(at) >= time.Hour }
	for one, all := range h.sent {
		if all = slices.DeleteFunc(all, old); len(all) == 0 {
			delete(h.sent, one)
		} else {
			h.sent[one] = all
		}
	}
	if all := h.sent[who]; len(all) >= most {
		return time.Hour - now.Sub(all[len(all)-most]), nil
	}
	h.sent[who] = append(h.sent[who], now)
	return 0, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if i := slices.IndexFunc(h.sent[who], now.Equal); i >= 0 {
			h.sent[who] = slices.Delete(h.sent[who], i, i+1)
		}
	}
}

// membersOnly is what the public address of a form for members says.
func (s *service) membersOnly(o opened) pageView {
	text := o.w.MembersNoName
	if o.Name != "" {
		text = fmt.Sprintf(o.w.Members, o.Name)
	}
	p := messageView(o.w.MembersTitle, text, o.Name, o.logo, o.w)
	p.Inside = insideURL(o.in, o.form)
	return p
}
