package main

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/cto-up/office-ext-go/officeexttest"
)

const meet = "meeting-1"

var dan = officeexttest.Guest("dan")

func (r *rig) inMeeting(by officeexttest.Writer, team, key string, input map[string]any) *officeexttest.Run {
	r.t.Helper()
	return r.in.RunInMeeting(by, meet, team, key, input)
}

func (r *rig) panelOf(by officeexttest.Writer, team string) inPanel {
	r.t.Helper()
	return dataOf[inPanel](r.t, r.inMeeting(by, team, "ctoup_forms_open", map[string]any{"view": "meeting"}))
}

func (r *rig) host(do, id string) *officeexttest.Run {
	r.t.Helper()
	return r.inMeeting(ana, team, "ctoup_forms_meeting", map[string]any{"do": do, "id": id})
}

func TestAFormInAMeeting(t *testing.T) {
	r := newRig(t)
	r.office.Knows("dan", "Dan the guest", "")
	r.office.Knows("ben", "Ben Okafor", "ben@acme.example")
	id := r.form(map[string]any{"title": "How was it?", "destination": toAnswers}, say, question{ID: "mail", Kind: askEmail, Label: "Your manager's address"})
	files := r.form(map[string]any{"title": "Plans"}, question{ID: "f", Kind: askFile, Label: "Plans", Max: ptr(1.0)})

	if p := r.panelOf(ana, team); len(p.Forms) != 1 || p.Forms[0].ID != id || !p.Team {
		t.Error("the forms to pick:", p)
	}
	if p := r.panelOf(dan, ""); len(p.Forms) != 0 || p.Team || p.Form != nil {
		t.Error("a guest picks a form:", p)
	}
	has(t, "a form of files", r.host(putIn, files).Sentence(), "asks for files")
	has(t, "a form of another team", r.inMeeting(ana, "team-2", "ctoup_forms_meeting", map[string]any{"do": putIn, "id": id}).Sentence(), "not there any more")

	if p := dataOf[inPanel](t, r.host(putIn, id)); !p.Mine || p.Counts.Answers != 0 || p.Results != nil || p.Shown {
		t.Error("the host:", p)
	}
	guest := r.panelOf(dan, "")
	has(t, "the guest's form", guest.Page, "How was it?", "You answer as Dan the guest", `name="email"`)
	if guest.Mine || guest.Counts != nil {
		t.Error("the guest:", guest)
	}
	member := r.panelOf(officeexttest.Person("ben"), "")
	hasNot(t, "the member's form", member.Page, `name="email"`)

	send := func(by officeexttest.Writer, page string, typed url.Values) tried {
		t.Helper()
		return dataOf[tried](t, r.inMeeting(by, "", "ctoup_forms_send", asSent(t, id, page, typed)))
	}
	if got := send(dan, guest.Page, url.Values{"q-say": {"Too long"}, inputEmail: {"dan@example.com"}, "q-mail": {"boss@example.com"}}); !got.Sent {
		t.Fatal(got.Page)
	}
	if got := send(officeexttest.Person("ben"), member.Page, url.Values{"q-say": {"Just right"}}); !got.Sent {
		t.Fatal(got.Page)
	}
	all := r.read(map[string]any{"id": id}).Answers
	if all[0].Quoted.Name != "Ben Okafor" || all[0].Quoted.Email != "ben@acme.example" || all[1].Quoted.Name != "Dan the guest" || all[1].Quoted.Email != "dan@example.com" {
		t.Error("who answered:", all)
	}

	// Nothing of the results leaves before the host says so.
	for name, by := range map[string]officeexttest.Writer{"the guest": dan, "a member": officeexttest.Person("ben"), "the host": ana} {
		raw := string(r.inMeeting(by, "", "ctoup_forms_open", map[string]any{"view": "meeting"}).Data())
		hasNot(t, name, raw, "Too long", "Just right", `"results"`)
	}
	has(t, "somebody else shows", r.inMeeting(officeexttest.Person("ben"), team, "ctoup_forms_meeting", map[string]any{"do": showAll, "id": id}).Sentence(), "Only who put this form in the meeting")
	if p := dataOf[inPanel](t, r.host(showAll, id)); p.Results == nil || p.Counts.Answers != 2 {
		t.Error("shown:", p)
	}
	raw := string(must1(json.Marshal(r.panelOf(dan, "").Results)))
	has(t, "the results", raw, "Too long", "Just right")
	hasNot(t, "the results", raw, "Ben Okafor", "ben@acme", "boss@", "manager", "dan@example.com")
	dataOf[inPanel](t, r.host(hideAll, id))
	if r.panelOf(dan, "").Results != nil {
		t.Error("the results stay after they are hidden")
	}

	if p := dataOf[inPanel](t, r.inMeeting(officeexttest.Person("ben"), team, "ctoup_forms_meeting", map[string]any{"do": takeOut, "id": id})); p.Form != nil {
		t.Error("somebody of the team does not take the form out")
	}
	has(t, "an answer after it", r.inMeeting(dan, "", "ctoup_forms_send", asSent(t, id, guest.Page, url.Values{"q-say": {"Late"}, inputEmail: {"dan@example.com"}})).Sentence(), "not there any more")
}

func ptr[T any](v T) *T { return &v }

func TestAMeetingOpensNothingElse(t *testing.T) {
	r := newRig(t)
	id, other := r.form(nil, say), r.form(map[string]any{"title": "Another"}, say)
	dataOf[inPanel](t, r.host(putIn, id))
	page := r.panelOf(dan, "").Page
	for name, run := range map[string]*officeexttest.Run{
		"the editor":             r.inMeeting(dan, "", "ctoup_forms_open", map[string]any{"id": id}),
		"a try":                  r.inMeeting(dan, "", "ctoup_forms_open", map[string]any{"id": id, "view": "try"}),
		"another form":           r.inMeeting(dan, "", "ctoup_forms_send", asSent(t, other, page, url.Values{"q-say": {"x"}, inputEmail: {lea}})),
		"a test card":            r.inMeeting(dan, "", "ctoup_forms_send", map[string]any{"id": id, "test": true, "answers": `{"q-say":["x"],"email":["a@b.co"]}`}),
		"the panel, from a page": r.run("ctoup_forms_open", map[string]any{"view": "meeting"}),
	} {
		if run.Status() != officeexttest.Failed || !strings.Contains(run.Sentence(), "not there any more") {
			t.Errorf("%s: %s %s", name, run.Status(), run.Sentence())
		}
	}
	other2 := r.in.RunInMeeting(dan, "meeting-2", "", "ctoup_forms_open", map[string]any{"view": "meeting"})
	if p := dataOf[inPanel](t, other2); p.Form != nil {
		t.Error("another meeting has the form")
	}

	members := r.form(map[string]any{"title": "Inside", "audience": toMembers}, say)
	dataOf[inPanel](t, r.host(putIn, members))
	if p := r.panelOf(dan, ""); p.Page != "" || !strings.Contains(p.Why, "Only members") {
		t.Error("a guest reads a form for members:", p)
	}
	if p := r.panelOf(officeexttest.Person("ben"), ""); p.Page == "" {
		t.Error("a member does not:", p.Why)
	}
	teams := r.form(map[string]any{"title": "Inside", "audience": toTeams, "teams": []string{"team-2"}}, say)
	dataOf[inPanel](t, r.host(putIn, teams))
	if p := r.panelOf(officeexttest.Person("ben"), ""); p.Page != "" || !strings.Contains(p.Why, "some teams") {
		t.Error("a member of no team of it reads it:", p)
	}
}

func TestAnAnonymousFormInAMeeting(t *testing.T) {
	r := newRig(t)
	id := r.form(map[string]any{"anonymous": true, "destination": toAnswers}, say)
	dataOf[inPanel](t, r.host(putIn, id))
	answer := func(who string) {
		t.Helper()
		by := officeexttest.Guest(who)
		r.office.Knows(who, "Name of "+who, "")
		page := r.panelOf(by, "").Page
		hasNot(t, "the page", page, "Name of", `name="email"`)
		if got := dataOf[tried](t, r.inMeeting(by, "", "ctoup_forms_send", asSent(t, id, page, url.Values{"q-say": {"word-of-somebody"}}))); !got.Sent {
			t.Fatal(got.Page)
		}
	}
	for _, who := range []string{"visitor-a", "visitor-b", "visitor-c", "visitor-d"} {
		answer(who)
	}
	p := dataOf[inPanel](t, r.host(showAll, id))
	if !p.Counts.Few || p.Counts.Answers != 0 || len(p.Results.Questions) != 0 || !p.Results.Counts.Few {
		t.Error("4 answers show:", p.Counts, p.Results)
	}
	answer("visitor-e")
	if got := r.panelOf(dan, "").Results; got.Counts.Answers != 5 || !strings.Contains(string(must1(json.Marshal(got))), "word-of-somebody") {
		t.Error("5 answers:", got)
	}
	answer("visitor-f")
	if got := r.panelOf(dan, "").Results; got.Counts.Answers != 5 {
		t.Error("one more answer shows alone:", got.Counts)
	}
	r.leaks("isitor-")

	r.exec(`UPDATE {prefix}_meetings SET added_at = now() - make_interval(days => $1)`, meetingDays+1)
	must(t, r.x.db.forgetOldMeetings(context.Background()))
	if n := r.count(`SELECT count(*) FROM {prefix}_meetings`); n != 0 {
		t.Error("an old meeting is kept")
	}
}
