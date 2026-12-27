package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	officeext "github.com/cto-up/office-ext-go"
	"github.com/cto-up/office-ext-go/officeexttest"
	"github.com/jackc/pgx/v5"
)

var say = question{ID: "say", Kind: askShort, Label: "Say", Required: true}

func (r *rig) form(set map[string]any, questions ...question) string {
	r.t.Helper()
	c := map[string]any{"title": "Buy a tool", "questions": questions}
	for k, v := range set {
		c[k] = v
	}
	return dataOf[savedForm](r.t, r.run("ctoup_forms_save", typedChange(c))).Form.ID
}

func (r *rig) set(id string, set map[string]any) *officeexttest.Run {
	r.t.Helper()
	set["id"] = id
	return r.run("ctoup_forms_save", typedChange(set))
}

// answerAs is what a member's page does: it asks for the form, and sends it.
func (r *rig) answerAs(who, team, id string, typed url.Values) *officeexttest.Run {
	r.t.Helper()
	by := officeexttest.Person(who)
	asked := r.in.RunOnPage(by, team, "ctoup_forms_open", map[string]any{"id": id, "view": "answer"})
	if asked.Status() != officeexttest.Done {
		return asked
	}
	return r.in.RunOnPage(by, team, "ctoup_forms_send", asSent(r.t, id, dataOf[tried](r.t, asked).Page, typed))
}

func asSent(t *testing.T, id, page string, typed url.Values) map[string]any {
	t.Helper()
	m := tokenIn.FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("no form is shown: %s", page)
	}
	all := url.Values{inputToken: {m[1]}, inputTrap: {""}}
	if strings.Contains(page, `name="seen" value="anonymous"`) {
		all.Set(inputSeen, seenAnonymous)
	}
	for k, v := range typed {
		all[k] = v
	}
	return map[string]any{"id": id, "answers": string(must1(json.Marshal(all)))}
}

func TestAFormForMembers(t *testing.T) {
	r := newRig(t)
	r.office.Knows("ben", "Ben Okafor", "ben@acme.example")
	id := r.form(map[string]any{"audience": toMembers}, say)
	in := map[string]any{"id": id, "view": "answer"}

	page := dataOf[tried](t, r.in.RunOnPage(officeexttest.Person("ben"), "team-2", "ctoup_forms_open", in))
	has(t, "the page of a member", page.Page, "Buy a tool", "You answer as Ben Okafor. The team that made this form sees it.", `name="q-say"`)
	hasNot(t, "the page of a member", page.Page, `name="email"`, "Continue later")
	if page.Edit || !dataOf[tried](t, r.run("ctoup_forms_open", in)).Edit {
		t.Error("only the team of a form changes it")
	}

	sent := dataOf[tried](t, r.answerAs("ben", "team-2", id, url.Values{"q-say": {"A drill"}, "email": {"boss@example.com"}, "person": {"ana"}, "name": {"Ana"}}))
	if !sent.Sent || !strings.Contains(sent.Page, "Thank you") {
		t.Error(sent)
	}
	r.deliver()
	cards := r.office.Cards()
	if len(cards) != 1 {
		t.Fatalf("%d cards", len(cards))
	}
	if who := fmt.Sprint(cards[0].Field(fieldPerson)); who != "[ben]" {
		t.Error("asked by", who)
	}
	has(t, "the card", cards[0].Description(), "by Ben Okafor, signed in to Office", "> A drill")
	if title := cards[0].Title(); title != "Buy a tool: Ben Okafor" {
		t.Error(title)
	}
	hasNot(t, "the card", cards[0].Description(), "boss@", "Nobody checked")
	if q := r.read(map[string]any{"id": id}).Answers[0].Quoted; q.Name != "Ben Okafor" || q.Email != "ben@acme.example" {
		t.Error("the answer is of", q)
	}
	if got := r.read(map[string]any{"id": id}); got.Answers[0].Card == nil || got.Answers[0].Card.Gone {
		t.Error("the card of a member's answer is not found", got.Answers[0].Card)
	}

	if got := dataOf[tried](t, r.answerAs("ben", "team-2", id, url.Values{"q-say": {""}})); got.Sent || !strings.Contains(got.Page, "Answer this question.") {
		t.Error("an empty answer:", got)
	}
}

func TestAFormForMembersIsRefusedToAStranger(t *testing.T) {
	r := newRig(t)
	id := r.form(nil, say)
	shown := r.visit("GET", "/"+id, nil)
	token := tokenIn.FindStringSubmatch(shown.body)[1]
	draft := r.visit("POST", "/"+id, url.Values{inputToken: {token}, "q-say": {"Half of it"}, inputLater: {"1"}})
	private := "p-" + strings.Split(strings.Split(draft.body, `/p-`)[1], `"`)[0]
	dataOf[savedForm](t, r.set(id, map[string]any{"audience": toMembers, "sites": []string{"https://www.example.com"}}))

	typed := url.Values{inputToken: {token}, inputTrap: {""}, "q-say": {"Let me in"}, inputEmail: {lea}}
	for name, got := range map[string]visited{
		"its link":   r.visit("GET", "/"+id, nil),
		"an answer":  r.visit("POST", "/"+id, typed),
		"its thanks": r.visit("GET", "/"+id+"/sent", nil),
		"a frame":    r.visit("GET", "/e-"+id, nil),
		"a draft":    r.visit("GET", "/"+private, nil),
	} {
		if got.Code != 403 {
			t.Errorf("%s: %d %s", name, got.Code, got.body)
		}
		has(t, name, got.body, "Only the members of", "/x/ctoup_forms/forms/answer/"+id, "Open it in Office")
		hasNot(t, name, got.body, "Buy a tool", "Say", "<form")
		has(t, name, got.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'")
	}
	if n := r.count(`SELECT count(*) FROM {prefix}_answers`); n != 0 {
		t.Error(n, "answers were kept")
	}
	if got := r.visit("GET", "/"+id, nil, "Accept-Language", "fr"); !strings.Contains(got.body, "réservé aux membres") {
		t.Error(got.body)
	}
	for name, by := range map[string]officeexttest.Writer{"an agent": {ID: "ana", Kind: officeext.WriterAgent}, "a guest": {ID: "g1", Kind: officeext.WriterGuest}, "nobody": {Kind: officeext.WriterPerson}} {
		run := officeext.Run{By: officeext.Writer{ID: by.ID, Kind: by.Kind}, TeamID: team, Input: must1(json.Marshal(map[string]any{"id": id, "view": "answer"}))}
		if _, err := r.x.inside(context.Background(), officeext.Installation{ID: r.in.ID}, run, id); err == nil {
			t.Error(name, "opens it")
		}
	}
}

func TestAFormForSomeTeams(t *testing.T) {
	r := newRig(t)
	id := r.form(map[string]any{"audience": toTeams, "teams": []string{"team-2"}}, say)
	typed := url.Values{"q-say": {"A drill"}}
	for of, ok := range map[string]bool{team: true, "team-2": true, "team-3": false} {
		got := r.answerAs("ben", of, id, typed)
		if ok != (got.Status() == officeexttest.Done) {
			t.Error(of, got.Status(), got.Sentence())
		}
		if !ok {
			has(t, of, got.Sentence(), "for some teams only", "at the top of this page")
			if found := r.in.FindThings(officeexttest.Person("ben"), []string{of}, "form", "buy"); len(found) > 0 {
				t.Error("found by", of)
			}
		}
	}
	mine := dataOf[struct{ ToAnswer []toAnswer }](t, r.in.RunOnPage(officeexttest.Person("ben"), "team-2", "ctoup_forms_list", nil)).ToAnswer
	if len(mine) != 1 || mine[0].ID != id {
		t.Error("to answer:", mine)
	}
}

func TestFormsAreFound(t *testing.T) {
	r := newRig(t)
	public := r.form(map[string]any{"title": "Ask for 100% of a garden"}, say)
	members := r.form(map[string]any{"title": "Ask for a day off", "audience": toMembers}, say)
	by := officeexttest.Person("ben")
	ids := func(all []officeext.Thing) (out []string) {
		for _, a := range all {
			out = append(out, a.ID+" "+a.TeamID)
		}
		slices.Sort(out)
		return out
	}
	want := func(name string, got []officeext.Thing, wants ...string) {
		t.Helper()
		if slices.Sort(wants); !slices.Equal(ids(got), wants) {
			t.Error(name, ids(got), wants)
		}
	}
	want("both, of its team", r.in.FindThings(by, []string{"team-2", team}, "form", "ASK FOR"), public+" "+team, members+" "+team)
	want("the one of all members", r.in.FindThings(by, []string{"team-2"}, "form", "ask for"), members+" team-2")
	want("a sign is a letter", r.in.FindThings(by, []string{team}, "form", "0% o"), public+" "+team)
	want("a link", r.in.DescribeThings(by, []string{"team-2"}, "form", public, members, "NOPE"), members+" team-2")
}

func TestAFormIsFoundByItsWords(t *testing.T) {
	r := newRig(t)
	leave := r.form(map[string]any{"title": "Request a day of leave"}, say)
	holiday := r.form(map[string]any{"title": "Demande de congé", "intro": "Vacances et jours de repos"}, say)
	rest := r.form(map[string]any{"title": "Un jour de repos"}, say)
	r.form(map[string]any{"title": "Lunch"}, say)
	for text, want := range map[string][]string{
		"leave request": {leave}, "CONGE": {holiday}, "congé demande": {holiday}, "vacances": {holiday}, "demande vacances": {holiday},
		"repos": {rest, holiday}, "leave lunch": nil, "  ": nil,
	} {
		var got []string
		for _, f := range r.in.FindThings(officeexttest.Person("ben"), []string{team}, "form", text) {
			got = append(got, f.ID)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
	r.exec(`UPDATE ctoup_forms_forms SET closes_at = now() - interval '1 hour' WHERE id = $1`, leave)
	if shut := r.in.FindThings(officeexttest.Person("ben"), []string{team}, "form", "leave"); len(shut) != 1 || shut[0].State != "Closed" {
		t.Error("closed:", shut)
	}
}

func TestWhatIsLookedForHasALimit(t *testing.T) {
	if _, err := wordsToFind(strings.Repeat("é", maxFind)); err != nil {
		t.Error(err)
	}
	if _, err := wordsToFind(strings.Repeat("é", maxFind+1)); err == nil || !strings.Contains(err.Error(), "201 characters; the limit is 200") {
		t.Error(err)
	}
}

func (r *rig) leaks(marks ...string) {
	r.t.Helper()
	rows, err := r.pg.Pool().Query(context.Background(), `SELECT tablename FROM pg_tables WHERE schemaname = current_schema() AND tablename LIKE 'ctoup\_forms\_%'`)
	must(r.t, err)
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	must(r.t, err)
	if len(tables) < 7 {
		r.t.Fatal("tables:", tables)
	}
	all := map[string]string{"the logs": r.logs.String()}
	for _, name := range tables {
		var text string
		must(r.t, r.pg.Pool().QueryRow(context.Background(), `SELECT COALESCE(string_agg(t::text, E'\n'), '') FROM `+name+` t`).Scan(&text))
		all[name] = text
	}
	for _, c := range r.office.Cards() {
		all["the card "+c.ID] = c.Title() + c.Description()
	}
	for where, text := range all {
		hasNot(r.t, where, text, marks...)
	}
}

func TestAnAnonymousAnswerNamesNobody(t *testing.T) {
	r := newRig(t)
	const address = "203.0.113.77"
	r.office.Knows("zebulon", "Zebulon Pike", "zebulon@acme.example")
	var manifestOf struct {
		Provides struct {
			Commands []struct {
				Key    string
				Forget bool
			}
		}
	}
	must(t, json.Unmarshal(manifest, &manifestOf))
	for _, c := range manifestOf.Provides.Commands {
		if (c.Key == "ctoup_forms_send" || c.Key == "ctoup_forms_open") && !c.Forget {
			t.Error("Office keeps who ran", c.Key)
		}
	}
	set := func(audience string) map[string]any {
		return map[string]any{"audience": audience, "anonymous": true, "destination": toAnswers}
	}
	public, members := r.form(set(toPublic), say), r.form(set(toMembers), say)
	shown := r.visit("GET", "/"+public, nil)
	has(t, "the public page", shown.body, "This form is anonymous", "once there are 5", `name="seen" value="anonymous"`)
	hasNot(t, "the public page", shown.body, `name="email"`, "Continue later")
	if promise, first := strings.Index(shown.body, "This form is anonymous"), strings.Index(shown.body, `name="q-say"`); promise > first {
		t.Error("the promise is after the questions")
	}

	changes := len(r.in.PageChanges())
	if got := r.send(public, url.Values{"q-say": {"Too hot"}, inputSeen: {seenAnonymous}, inputEmail: {lea}, "name": {"Zebulon"}}, "X-Real-IP", address, "User-Agent", "Browser-of-Zebulon"); got.Code != 303 {
		t.Fatal(got.Code, got.body)
	}
	if got := dataOf[tried](t, r.answerAs("zebulon", team, members, url.Values{"q-say": {"Too cold"}, inputEmail: {lea}})); !got.Sent {
		t.Fatal(got)
	}
	r.deliver()
	if n := len(r.in.PageChanges()); n != changes {
		t.Error("the open page of the team was told that somebody answered")
	}
	r.leaks("ebulon", lea, address, r.x.sign("network", address), r.x.sign("person", "zebulon"), r.x.sign("sender", lea), r.x.sign("network", address+"\n"))
	if n := r.count(`SELECT count(*) FROM {prefix}_answers WHERE sent_at = date_trunc('day', sent_at) AND next_at = sent_at AND sender = '' AND network = '' AND ref = '' AND id >= $1`, int64(firstRandom)); n != 2 {
		t.Error("a time to the minute, or an order, is kept")
	}
	if n := len(r.office.Cards()); n != 0 {
		t.Error(n, "cards")
	}
}

func TestAnonymousAnswersAreReadTogether(t *testing.T) {
	r := newRig(t)
	id := r.form(map[string]any{"anonymous": true, "destination": toAnswers}, say)
	send := func(texts ...string) {
		for _, x := range texts {
			if got := r.send(id, url.Values{"q-say": {x}, inputSeen: {seenAnonymous}}); got.Code != 303 {
				t.Fatal(got.Code, got.body)
			}
		}
	}
	listed := func() counts {
		for _, f := range dataOf[struct{ Forms []listedForm }](t, r.run("ctoup_forms_list", nil)).Forms {
			if f.ID == id {
				return f.counts
			}
		}
		return counts{}
	}
	hidden := func(when string) {
		t.Helper()
		for name, run := range map[string]*officeexttest.Run{
			"the summary":        r.run("ctoup_forms_answers", map[string]any{"id": id, "view": viewSummary}),
			"the list":           r.run("ctoup_forms_answers", map[string]any{"id": id}),
			"the export":         r.run("ctoup_forms_export", map[string]any{"id": id, "format": "csv"}),
			"an agent's summary": r.in.Run(officeexttest.Writer{ID: "ana", Kind: "agent"}, nil, "ctoup_forms_answers", map[string]any{"id": id, "view": viewSummary}),
			"an agent's list":    r.in.Run(officeexttest.Writer{ID: "ana", Kind: "agent"}, nil, "ctoup_forms_answers", map[string]any{"id": id}),
		} {
			hasNot(t, when+", "+name, run.Sentence()+string(run.Data()), "word-", `"answers":3`, `"answers":4`)
		}
		if c := listed(); !c.Few || c.Answers != 0 {
			t.Error(when, "the list of forms says", c)
		}
	}
	send("word-1", "word-2", "word-3", "word-4")
	hidden("4 answers")
	dataOf[savedForm](t, r.set(id, map[string]any{"closesAt": time.Now().Add(-time.Hour)}))
	hidden("4 answers of a closed form")
	dataOf[savedForm](t, r.set(id, map[string]any{"closesAt": nil}))

	send("word-5", "word-6")
	if c := listed(); c.Answers != 5 {
		t.Error("the list says", c.Answers, "before they are read")
	}
	if got := r.summary(id); got.Counts.Answers != 6 || got.Counts.Few || !got.Anonymous || !strings.Contains(string(must1(json.Marshal(got.Questions))), "word-") {
		t.Error("read together:", got)
	}
	send("word-7")
	if got := r.summary(id); got.Counts.Answers != 6 || strings.Contains(string(must1(json.Marshal(got.Questions))), "word-7") {
		t.Error("one more is read alone:", got)
	}
	all := r.read(map[string]any{"id": id})
	if len(all.Answers) != 6 || !all.Answers[0].At.IsZero() {
		t.Error(len(all.Answers), "answers,", all.Answers[0].At)
	}
	csv := string(r.run("ctoup_forms_export", map[string]any{"id": id, "format": "csv"}).Given()[0].Data)
	has(t, "the export", csv, "Say", "word-1")
	hasNot(t, "the export", csv, "word-7", "Sent", "Email", "Card", itoa(time.Now().Year()))
	send("word-8", "word-9", "word-10", "word-11")
	if got := r.summary(id); got.Counts.Answers != 11 {
		t.Error("five more:", got.Counts)
	}
}

func TestAFormTurnsAnonymousOnlyBeforeItsFirstAnswer(t *testing.T) {
	r := newRig(t)
	id := r.form(map[string]any{"destination": toAnswers}, say)
	before := tokenIn.FindStringSubmatch(r.visit("GET", "/"+id, nil).body)[1]
	dataOf[savedForm](t, r.set(id, map[string]any{"anonymous": true}))

	old := r.visit("POST", "/"+id, url.Values{inputToken: {before}, inputTrap: {""}, "q-say": {"Typed before"}, inputEmail: {lea}})
	if old.Code != 422 {
		t.Error("a page that asked for an address is taken:", old.Code)
	}
	has(t, "the page that turned", old.body, "who sees the answers has changed", "Typed before", "This form is anonymous")

	if got := r.send(id, url.Values{"q-say": {"One"}, inputSeen: {seenAnonymous}}); got.Code != 303 {
		t.Fatal(got.body)
	}
	got := r.set(id, map[string]any{"anonymous": false})
	has(t, "back to names", got.Sentence(), "was promised that nobody sees who they are", "Make another form")

	named := r.form(map[string]any{"destination": toAnswers}, say)
	r.send(named, url.Values{"q-say": {"One"}, inputEmail: {lea}})
	got = r.set(named, map[string]any{"anonymous": true})
	has(t, "to anonymous", got.Sentence(), "cannot become anonymous", "Make another form")
	if n := r.count(`SELECT count(*) FROM {prefix}_forms WHERE id = $1 AND NOT anonymous`, named); n != 1 {
		t.Error("it turned")
	}
}

func TestWhatAnAnonymousFormMayNotAsk(t *testing.T) {
	r := newRig(t)
	for want, c := range map[string]struct {
		set map[string]any
		q   question
	}{
		"a card says when it was made":        {map[string]any{"destination": toCards}, say},
		"asks for an email address":           {nil, question{ID: "m", Kind: askEmail, Label: "Mail"}},
		"or a phone number":                   {nil, question{ID: "m", Kind: askPhone, Label: "Phone"}},
		"closes after 5 answers or more, not": {map[string]any{"maxAnswers": group - 1}, say},
	} {
		set := map[string]any{"title": "T", "anonymous": true, "destination": toAnswers, "questions": []question{c.q}}
		for k, v := range c.set {
			set[k] = v
		}
		has(t, want, r.run("ctoup_forms_save", typedChange(set)).Sentence(), want)
	}
	r.form(map[string]any{"anonymous": true, "destination": toAnswers, "maxAnswers": group}, say)
}

func TestLimitsOfAnAudience(t *testing.T) {
	r := newRig(t)
	many := func(n int, of string) (out []string) {
		for i := range n {
			out = append(out, fmt.Sprintf(of, i))
		}
		return out
	}
	long := func(n int) string { return "https://" + strings.Repeat("a", n-len("https://")-4) + ".com" }
	for name, c := range map[string]struct {
		at, over map[string]any
		says     string
	}{
		"sites": {map[string]any{"sites": many(maxSites, "https://s%d.example.com")}, map[string]any{"sites": many(maxSites+1, "https://s%d.example.com")}, "11 websites; the limit is 10. Remove 1."},
		"site":  {map[string]any{"sites": []string{long(maxSite)}}, map[string]any{"sites": []string{long(maxSite + 1)}}, "is 201 characters; the limit is 200"},
		"teams": {map[string]any{"audience": toTeams, "teams": many(maxTeams, "t-%d")}, map[string]any{"audience": toTeams, "teams": many(maxTeams+1, "t-%d")}, "21 teams may answer; the limit is 20"},
	} {
		id := r.form(c.at, say)
		got := r.set(id, c.over)
		has(t, name, got.Sentence(), c.says)
	}
	for _, bad := range []string{"http://example.com", "https://example.com/", "https://example.com/page", "https://*.example.com", "https://example.com; script-src *", "https://me@example.com", "https://exämple.com", "example.com", "https://", "null", "*"} {
		if got := r.run("ctoup_forms_save", typedChange(map[string]any{"title": "T", "sites": []string{bad}})); got.Status() != officeexttest.Failed || !strings.Contains(got.Sentence(), "is not the address of a website") {
			t.Errorf("%q: %s %s", bad, got.Status(), got.Sentence())
		}
	}
	id := r.form(map[string]any{"sites": []string{"https://WWW.Example.com:8443"}, "teams": nil}, say)
	has(t, "a port, in small letters", r.visit("GET", "/e-"+id, nil).Header().Get("Content-Security-Policy"), "frame-ancestors https://www.example.com:8443;")
}

func TestCeilingsInsideOffice(t *testing.T) {
	r := newRig(t)
	named := r.form(map[string]any{"audience": toMembers, "destination": toAnswers}, say)
	hidden := r.form(map[string]any{"audience": toMembers, "destination": toAnswers, "anonymous": true}, say)
	for _, id := range []string{named, hidden} {
		for i := range maxFromEmail {
			if got := dataOf[tried](t, r.answerAs("ben", team, id, url.Values{"q-say": {itoa(i)}})); !got.Sent {
				t.Fatal(i, got.Page)
			}
		}
		got := dataOf[tried](t, r.answerAs("ben", team, id, url.Values{"q-say": {"One more"}}))
		if got.Sent {
			t.Error("one over the limit is taken")
		}
		has(t, "one over", got.Page, "you have sent 5 answers within an hour", "One more")
		if got := dataOf[tried](t, r.answerAs("ana", team, id, url.Values{"q-say": {"Mine"}})); !got.Sent {
			t.Error("somebody else is refused")
		}
	}
	public := r.form(map[string]any{"destination": toAnswers, "anonymous": true}, say)
	for i := range maxFromNetwork + 1 {
		got := r.send(public, url.Values{"q-say": {itoa(i)}, inputSeen: {seenAnonymous}}, "X-Real-IP", "198.51.100.4")
		if want := map[bool]int{true: 303, false: 429}[i < maxFromNetwork]; got.Code != want {
			t.Fatal(i, got.Code)
		}
	}
	r.exec(`INSERT INTO {prefix}_answers (installation_id, form_id, key, ref, inside) SELECT $1, $2, 'many' || n, 'r', true FROM generate_series(1, $3) n`, r.in.ID, named, maxInsideADay-2*(maxFromEmail+1)-1)
	if got := dataOf[tried](t, r.answerAs("zoe", team, named, url.Values{"q-say": {"The last"}})); !got.Sent {
		t.Error("the last of the day:", got.Page)
	}
	has(t, "over the day", dataOf[tried](t, r.answerAs("zoe", team, named, url.Values{"q-say": {"Late"}})).Page, "2000 answers arrived within a day")
	if got := r.send(r.form(nil, say), url.Values{"q-say": {"A visitor"}, inputEmail: {lea}}); got.Code != 303 {
		t.Error("the members' answers count against visitors", got.Code)
	}
}

func TestAnAnswerCountedInMemoryGoesAfterAnHour(t *testing.T) {
	var h hourly
	now := time.Now()
	for range 2 {
		if wait, _ := h.take("a", 2, now); wait != 0 {
			t.Fatal(wait)
		}
	}
	if wait, _ := h.take("a", 2, now.Add(10*time.Minute)); wait != 50*time.Minute {
		t.Error(wait)
	}
	_, back := h.take("b", 2, now)
	back()
	if wait, _ := h.take("a", 2, now.Add(time.Hour)); wait != 0 || len(h.sent["b"]) != 0 {
		t.Error(wait, h.sent)
	}
}

func TestTheScriptOfAWebsite(t *testing.T) {
	r := newRig(t)
	got := r.visit("GET", "/embed", nil)
	if got.Code != 200 || got.Header().Get("Content-Type") != "text/javascript; charset=utf-8" || got.Header().Get("Cross-Origin-Resource-Policy") != "cross-origin" {
		t.Error(got.Code, got.Header())
	}
	if len(got.body) > 4<<10 {
		t.Error(len(got.body), "bytes")
	}
	hasNot(t, "the script", got.body, "cookie", "localStorage", "fetch(", "window.", "globalThis")

	id := r.form(map[string]any{"sites": []string{"https://www.example.com", "https://shop.example.com"}}, say)
	page := r.visit("GET", "/e-"+id, nil)
	has(t, "the framed page", page.Header().Get("Content-Security-Policy"), "frame-ancestors https://www.example.com https://shop.example.com;", "sandbox allow-forms allow-scripts")
	has(t, "the framed page", page.body, `class="framed"`, `framePage("`+id+`", ["https://www.example.com","https://shop.example.com"])`, `/e-`+id+`"`)
	has(t, "the form by its link", r.visit("GET", "/"+id, nil).Header().Get("Content-Security-Policy"), "frame-ancestors 'none'")
	has(t, "a form without a site", r.visit("GET", "/e-"+r.form(nil, say), nil).Header().Get("Content-Security-Policy"), "frame-ancestors 'none'")
	has(t, "no form", r.visit("GET", "/e-NOPE", nil).Header().Get("Content-Security-Policy"), "frame-ancestors 'none'")

	token := tokenIn.FindStringSubmatch(page.body)[1]
	sent := r.visit("POST", "/e-"+id, url.Values{inputToken: {token}, inputTrap: {""}, "q-say": {"Hello"}, inputEmail: {lea}})
	next := sent.Header().Get("Location")
	has(t, "after sending", next, "/e-p-")
	after := r.visit("GET", strings.TrimPrefix(next, "/public/"+r.in.ID), nil)
	has(t, "the request, framed", after.Header().Get("Content-Security-Policy"), "frame-ancestors https://www.example.com")
	hasNot(t, "the link to keep", strings.Split(strings.Split(after.body, `<input readonly value="`)[1], `"`)[0], "/e-")
	for _, v := range []visited{got, page, sent, after} {
		if c := v.Header().Values("Set-Cookie"); len(c) > 0 {
			t.Error("a cookie:", c)
		}
	}
}
