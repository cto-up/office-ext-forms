package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	officeext "github.com/cto-up/office-ext-go"
	"github.com/cto-up/office-ext-go/officeexttest"
)

var addressIn = regexp.MustCompile(`readonly value="[^"]*/go/forms/(p-[^"]+)"`)

// privateIn is the private link a page gives.
func (v visited) privateIn(t *testing.T) string {
	t.Helper()
	m := addressIn.FindStringSubmatch(v.body)
	if m == nil {
		t.Fatalf("%d: no private link: %s", v.Code, v.body)
	}
	return m[1]
}

// ask sends a request, makes its card, and gives its private link.
func (r *rig) ask(id string) (token string, card *officeexttest.Card) {
	r.t.Helper()
	got := r.send(id, url.Values{inputEmail: {lea}, "q-need": {"A tree"}})
	if got.Code != http.StatusSeeOther {
		r.t.Fatal(got.Code, got.body)
	}
	token = r.follow(got).privateIn(r.t)
	r.deliver()
	cards := r.office.Cards()
	return token, cards[len(cards)-1]
}

// follow goes where an answer sends the browser.
func (r *rig) follow(v visited) visited {
	r.t.Helper()
	return r.visit("GET", strings.TrimPrefix(v.Header().Get("Location"), "/public/"+r.in.ID), nil)
}

// onCard has Office say this of every card.
func (r *rig) onCard(status string) {
	r.office.Answer("office_get_item", func(json.RawMessage) (any, error) {
		return map[string]any{
			"status": status, "title": "Secret title", "column": "Waiting for Bob's yes", "columnId": "column-9",
			"owner": map[string]any{"id": "bob", "name": "Bob Martin"}, "comments": []any{map[string]any{"text": "She never pays"}},
		}, nil
	})
}

func (r *rig) moved(card, status string) {
	r.t.Helper()
	r.onCard(status)
	r.in.Event("item.moved", map[string]any{"id": card, "teamId": team, "ownerId": "bob"})
}

func (r *rig) writes(by officeexttest.Writer, card *officeexttest.Card, id, text string) map[string]any {
	r.t.Helper()
	p := card.Panel(requestApp)
	p.Write(by, officeext.Put(id, map[string]any{"type": "message", "text": text, "status": "to_send", "author": ""}))
	r.in.Event("app.changed", map[string]any{"id": card.ID, "itemId": card.ID, "app": requestApp, "elements": []string{id}})
	eventually(r.t, "the message "+id+" is settled", func() bool { return p.Element(id)["status"] != "to_send" })
	return p.Element(id)
}

const goneSays = "This link does not work"

func (r *rig) gone(token string) string {
	r.t.Helper()
	got := r.visit("GET", "/"+token, nil)
	if got.Code != http.StatusNotFound || !strings.Contains(got.body, goneSays) {
		r.t.Errorf("%d %s", got.Code, got.body)
	}
	return regexp.MustCompile(`nonce="[^"]+"`).ReplaceAllString(got.body, "")
}

func TestARequestIsFollowed(t *testing.T) {
	r := newRig(t)
	id := dataOf[savedForm](t, r.run("ctoup_forms_save", typedChange(map[string]any{
		"title": "Ask for a garden", "thanks": "We call you on Monday.", "questions": []question{of("need", true)}, "handled": "The gardener is on it",
	}))).Form.ID
	token, card := r.ask(id)
	if n := r.count(`SELECT count(*) FROM {prefix}_links WHERE hash = $1`, token) + r.count(`SELECT count(*) FROM {prefix}_answers WHERE told::text LIKE '%' || $1 || '%' OR said::text LIKE '%' || $1 || '%' OR key = $1`, token); n != 0 {
		t.Error("the token itself is kept")
	}
	page := r.visit("GET", "/"+token+"/sent", nil)
	has(t, "the page after", page.body, "Your answers are sent", "We call you on Monday.", "Send another answer", "at the latest", "until 90 days after your request is done", `name="robots" content="noindex"`)
	if page.Header().Get("X-Robots-Tag") != "noindex" || page.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Error(page.Header())
	}
	if got := card.Panel(requestApp).Element("request"); got["from"] != lea {
		t.Error("the card does not say that somebody follows it:", got)
	}

	states := func(body string) string {
		m := regexp.MustCompile(`(?s)<ol class="states".*?</ol>`).FindString(body)
		return strings.Join(strings.Fields(regexp.MustCompile(`<li class="(\w*)"[^>]*>|<[^>]+>`).ReplaceAllString(m, " $1 ")), " ")
	}
	today := english.day(now(r))
	see := func() string { return states(r.visit("GET", "/"+token, nil).body) }
	if got := see(); got != "on Received "+today+" The gardener is on it Done" {
		t.Error(got)
	}
	r.moved(card.ID, "REVIEW")
	want := "past Received " + today + " on The gardener is on it " + today + " Done"
	eventually(t, "it is handled", func() bool { return see() == want })
	r.moved(card.ID, "DONE")
	eventually(t, "it is done", func() bool {
		return see() == "past Received "+today+" past The gardener is on it "+today+" on Done "+today
	})
	has(t, "a request that is done", r.visit("GET", "/"+token, nil).body, "It works until "+english.day(now(r).AddDate(0, 0, followDays)))
	r.moved(card.ID, "TODO")
	eventually(t, "it is open again", func() bool { return see() == "on Received "+today+" The gardener is on it Done" })

	// All of what the page returns, in each of its ways.
	r.writes(ana, card, "m1", "Which tree?")
	all := ""
	for _, path := range []string{"", "/sent", "/replied"} {
		got := r.visit("GET", "/"+token+path, nil)
		all += got.body + strings.Join(got.Header().Values("Link"), "")
	}
	all = regexp.MustCompile(`name="token" value="[^"]+"`).ReplaceAllString(all, "")
	has(t, "the private page", all, "The team", "Which tree?")
	hasNot(t, "the private page", all, "Bob", "bob", "ana", "Waiting for", "To plan", "She never pays", "Secret title", "REVIEW", "column-9", card.ID, lea)
	hasNot(t, "the log", r.logs.String(), token)
}

func TestMessagesOfARequest(t *testing.T) {
	r := newRig(t)
	id := r.made(of("need", true)).Form.ID
	token, card := r.ask(id)
	if got := r.writes(ana, card, "m1", " Which <b>tree</b>?\n"); got["status"] != "sent" || got["text"] != "Which <b>tree</b>?" || got["at"] == nil {
		t.Fatal(got)
	}
	page := r.visit("GET", "/"+token, nil)
	has(t, "the private page", page.body, "Which &lt;b&gt;tree&lt;/b&gt;?")

	mark := tokenIn.FindStringSubmatch(page.body)[1]
	say := func(text string) visited {
		return r.visit("POST", "/"+token, url.Values{inputToken: {mark}, inputTrap: {""}, inputText: {text}})
	}
	if got := say(strings.Repeat("é", maxMessage+1)); got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.body, "This is 2001 characters; the limit is 2000. Take off 1.") || !strings.Contains(got.body, strings.Repeat("é", maxMessage+1)) {
		t.Error(got.Code, got.body[:200])
	}
	has(t, "an empty message", say(" ").body, "Answer this question.")
	long := strings.Repeat("é", maxMessage)
	for range 2 {
		got := say(long)
		if got.Code != http.StatusSeeOther || got.Header().Get("Location") != "/public/"+r.in.ID+"/"+token+"/replied" {
			t.Fatal(got.Code, got.body)
		}
		has(t, "the page after", r.follow(got).body, "Your message is sent", long)
	}
	p := card.Panel(requestApp)
	var replies []string
	for _, id := range p.WrittenBy(officeexttest.Service) {
		if p.Element(id)["type"] == "reply" {
			replies = append(replies, id)
		}
	}
	if len(replies) != 1 || p.Element(replies[0])["text"] != long {
		t.Fatalf("%q", replies)
	}

	// Office does not answer: the message is kept, and the card has it later.
	r.office.Down()
	if got := say("One more"); got.Code != http.StatusSeeOther {
		t.Fatal(got.Code, got.body)
	}
	r.office.Up()
	r.exec(`UPDATE {prefix}_links SET tell_at = now() WHERE tell_at IS NOT NULL`)
	r.deliver()
	if n := len(p.WrittenBy(officeexttest.Service)); n != 4 {
		t.Errorf("%d elements of the service: the request, the team's message and two replies", n)
	}

	for i := range maxMessagesDay - 2 {
		if got := say("n " + itoa(i)); got.Code != http.StatusSeeOther {
			t.Fatal(i, got.Code)
		}
	}
	over := say("Too many")
	if over.Code != http.StatusTooManyRequests || over.Header().Get("Retry-After") == "" {
		t.Error(over.Code)
	}
	has(t, "a message over the ceiling", over.body, "10 messages from you within a day", "in 24 hours", ">\nToo many</textarea>")

	// The team has its own ten a day, and only people speak for it.
	for i := range maxMessagesDay - 1 {
		if got := r.writes(ana, card, "n"+itoa(i), "n"); got["status"] != "sent" {
			t.Fatal(i, got)
		}
	}
	for _, c := range []struct {
		by             officeexttest.Writer
		id, text, want string
	}{{ana, "x1", "Too many", notDay}, {officeexttest.Agent("ana"), "x2", "I am the team", notPerson}, {ana, "x3", " ", notEmpty}, {ana, "x4", strings.Repeat("a", maxMessage+1), notLong}} {
		if got := r.writes(c.by, card, c.id, c.text); got["status"] != "refused" || got["reason"] != c.want || got["text"] != c.text {
			t.Errorf("%s: %v", c.id, got)
		}
	}
	// What was sent is what the visitor read, whoever changes it on the card.
	p.Write(ana, officeext.Patch("m1", map[string]any{"text": "I never said that"}))
	r.in.Event("app.changed", map[string]any{"id": card.ID, "app": requestApp, "elements": []string{"m1"}})
	eventually(t, "the message is as it was sent", func() bool { return p.Element("m1")["text"] == "Which <b>tree</b>?" })
	hasNot(t, "the private page", r.visit("GET", "/"+token, nil).body, "I am the team", "I never said", "Too many")

	r.exec(`INSERT INTO {prefix}_messages (link_id, element, ours, text, told, at) SELECT (SELECT max(id) FROM {prefix}_links), 'old' || n, true, 'x', true, now() - interval '3 days' FROM generate_series(1, $1::int) n`, maxMessages)
	has(t, "a request with all its messages", say("Hello?").body, "has 200 messages, the limit")
	hasNot(t, "the log", r.logs.String(), token)
}

func TestALinkThatDoesNotWorkSaysOneThing(t *testing.T) {
	r := newRig(t)
	id := r.made(of("need", true)).Form.ID
	want := r.gone("p-" + strings.Repeat("0", 32))
	same := func(what, token string) {
		t.Helper()
		if got := r.gone(token); got != want {
			t.Errorf("%s says something else: %s", what, got)
		}
		if got := r.visit("POST", "/"+token, url.Values{inputText: {"Hello"}}); got.Code != http.StatusNotFound {
			t.Errorf("%s takes a message: %d", what, got.Code)
		}
	}
	token, _ := r.ask(id)
	r.exec(`UPDATE {prefix}_links SET state = 'done', done_at = now() - interval '89 days'`)
	if got := r.visit("GET", "/"+token, nil); got.Code != http.StatusOK {
		t.Error("89 days after:", got.Code)
	}
	r.exec(`UPDATE {prefix}_links SET done_at = now() - interval '90 days'`)
	same("one that ended", token)
	must(t, r.x.db.forgetOldLinks(t.Context()))
	if n := r.count(`SELECT count(*) FROM {prefix}_links`); n != 0 {
		t.Error("it is still kept")
	}

	token, card := r.ask(id)
	r.writes(ana, card, "m1", "Hello")
	r.run("ctoup_forms_delete", map[string]any{"email": strings.ToUpper(lea)})
	same("one that was erased", token)
	if n := r.count(`SELECT count(*) FROM {prefix}_links`) + r.count(`SELECT count(*) FROM {prefix}_messages`); n != 0 {
		t.Error("what was written is still kept")
	}
	if got := r.writes(ana, card, "m2", "Are you there?"); got["reason"] != notEnded {
		t.Error(got)
	}

	// The form keeps answers 30 days: the link does not outlive its answer.
	r.run("ctoup_forms_save", typedChange(map[string]any{"id": id, "keepFor": keepMonth}))
	token, _ = r.ask(id)
	r.exec(`UPDATE {prefix}_answers SET sent_at = now() - interval '30 days'`)
	same("one whose answer is erased", token)

	// Nobody would read a message for a card that is gone.
	token, _ = r.ask(id)
	r.office.Answer("office_app_apply_ops", func(json.RawMessage) (any, error) { return nil, errors.New("not_found: no such card") })
	shown := r.visit("GET", "/"+token, nil)
	if got := r.visit("POST", "/"+token, url.Values{inputToken: {tokenIn.FindStringSubmatch(shown.body)[1]}, inputText: {"Hello"}}); got.Code != http.StatusNotFound {
		t.Error("a message for a card that is gone:", got.Code)
	}
	same("one whose card is gone", token)

	other := r.office.Install(nil)
	if status, page := other.Visit("GET", token, nil); status != http.StatusNotFound || !strings.Contains(page, goneSays) {
		t.Error("at another organization:", status)
	}
}

func TestAFormThatNobodyFollows(t *testing.T) {
	r := newRig(t)
	id := r.made(of("need", true)).Form.ID
	token, _ := r.ask(id)
	over := r.run("ctoup_forms_save", typedChange(map[string]any{"id": id, "done": strings.Repeat("é", maxState+1)}))
	has(t, "a name of a state that is too long", over.Sentence(), "The name of the third state is 41 characters; the limit is 40. Take off 1.")
	f := dataOf[savedForm](t, r.run("ctoup_forms_save", typedChange(map[string]any{"id": id, "follow": false, "done": strings.Repeat("é", maxState)}))).Form
	if f.Follow {
		t.Error("it is on")
	}
	got := r.send(id, url.Values{inputEmail: {lea}, "q-need": {"No link"}})
	if want := "/public/" + r.in.ID + "/" + id + "/sent"; got.Header().Get("Location") != want {
		t.Error(got.Header().Get("Location"))
	}
	hasNot(t, "the page after", r.follow(got).body, "Your private link", "/p-")
	r.deliver()
	if cards := r.office.Cards(); cards[len(cards)-1].Panel(requestApp).Version() != 0 {
		t.Error("the card has the panel")
	}
	if got := r.visit("GET", "/"+token, nil); got.Code != http.StatusOK {
		t.Error("a link that was given before goes on:", got.Code)
	}
	survey := r.survey(nil, question{ID: "say", Kind: askShort, Label: "Say"})
	if got := r.send(survey, url.Values{inputEmail: {lea}}); !strings.HasSuffix(got.Header().Get("Location"), survey+"/sent") {
		t.Error("an answer without a card has nothing to follow:", got.Header().Get("Location"))
	}
}

func TestContinueLater(t *testing.T) {
	r := newRig(t)
	id := r.made(question{ID: "say", Kind: askLong, Label: "Say"}, question{ID: "how", Kind: askNumber, Label: "How many?"},
		question{ID: "days", Kind: askChoices, Label: "Days", Choices: []choice{{"a", "Monday"}, {"b", "Tuesday"}}},
		question{ID: "best", Kind: askRanking, Label: "Best", Choices: []choice{{"a", "Oak"}, {"b", "Elm"}}},
		question{ID: "plan", Kind: askFile, Label: "Plan", Required: true}).Form.ID
	typed := url.Values{inputEmail: {"lea@"}, "q-say": {"A <b>tree</b>"}, "q-how": {"many"}, "q-days": {"a", "b"}, "q-best-a": {"2"}, inputLater: {"1"}, "q-other": {"Not a question"}}
	kept := r.send(id, typed, "X-Real-IP", "192.0.2.1")
	if kept.Code != http.StatusOK {
		t.Fatal(kept.Code, kept.body)
	}
	token := kept.privateIn(t)
	has(t, "the page after", kept.body, "until "+english.day(now(r).AddDate(0, 0, draftDays)), "Files are not kept", "A &lt;b&gt;tree&lt;/b&gt;")
	if n := r.count(`SELECT count(*) FROM {prefix}_links WHERE hash = $1 OR typed::text LIKE '%Not a question%' OR typed::text LIKE '%token%' OR network = '192.0.2.1'`, token); n != 0 {
		t.Error("more is kept than the answers")
	}
	if n := r.count(`SELECT count(*) FROM {prefix}_answers`); n != 0 {
		t.Error("a draft is an answer")
	}

	back := r.visit("GET", "/"+token, nil)
	has(t, "the form again", back.body, "Your answers are here again", "A &lt;b&gt;tree&lt;/b&gt;", `value="many"`, `value="lea@"`, `value="b" checked`, "<option selected>2</option>", `action="/public/`+r.in.ID+"/"+id+`"`)
	hasNot(t, "the form again", back.body, "The form changed")

	// Kept again from there: the same link, with what is typed now.
	again := url.Values{"q-say": {"An elm"}, "q-how": {"3"}, inputLater: {"1"}, inputDraft: {token}, inputEmail: {lea}}
	if got := r.send(id, again).privateIn(t); got != token || r.count(`SELECT count(*) FROM {prefix}_links`) != 1 {
		t.Error("a second link")
	}
	// The form changes: what still fits is there.
	r.run("ctoup_forms_save", typedChange(map[string]any{"id": id, "removed": []string{"how", "plan"}, "questions": []map[string]any{{"id": "say", "label": "Say more"}}}))
	changed := r.visit("GET", "/"+token, nil)
	has(t, "a form that changed", changed.body, "The form changed meanwhile", "Say more", "An elm")
	hasNot(t, "a form that changed", changed.body, "How many?")

	// A correction keeps the link, and sending erases the draft.
	wrong := r.send(id, url.Values{inputDraft: {token}, inputEmail: {"lea@"}, "q-say": {"An elm"}})
	if wrong.Code != http.StatusUnprocessableEntity || wrong.privateIn(t) != token {
		t.Error(wrong.Code)
	}
	sent := r.send(id, url.Values{inputDraft: {token}, inputEmail: {lea}, "q-say": {"An elm"}})
	if sent.Code != http.StatusSeeOther {
		t.Fatal(sent.Code, sent.body)
	}
	r.gone(token)
	if n := r.count(`SELECT count(*) FROM {prefix}_links WHERE typed IS NOT NULL`); n != 0 {
		t.Error("the draft is still kept")
	}
	hasNot(t, "the log", r.logs.String(), token)
}

func TestADraftHasLimits(t *testing.T) {
	r := newRig(t)
	id := r.made(question{ID: "a", Kind: askLong, Label: "A"}, question{ID: "b", Kind: askLong, Label: "B"}, question{ID: "c", Kind: askLong, Label: "C"}).Form.ID
	from := 0
	later := func(typed url.Values) visited {
		from++
		typed.Set(inputLater, "1")
		return r.send(id, typed, "X-Real-IP", "192.0.2."+itoa(from%200))
	}
	full := strings.Repeat("é", maxLong)
	if got := later(url.Values{"q-a": {full}, "q-b": {full}, "q-c": {full}}); got.Code != http.StatusOK {
		t.Error("at the limit:", got.Code)
	}
	over := later(url.Values{"q-a": {full + "é"}})
	if over.Code != http.StatusUnprocessableEntity {
		t.Error("over the limit:", over.Code)
	}
	has(t, "a text over the limit", over.body, "This is 4001 characters; the limit is 4000. Take off 1.", full+"é")
	over = later(url.Values{"q-a": {full}, "q-b": {full}, "q-c": {full}, inputEmail: {"a"}})
	has(t, "all of it over the limit", over.body, "Your answers are 12001 characters in all; the limit is 12000. Take 1 off")
	has(t, "nothing typed", later(url.Values{}).body, "nothing to keep yet")

	for i := range maxDraftsNetwork {
		if got := r.send(id, url.Values{"q-a": {itoa(i)}, inputLater: {"1"}}, "X-Real-IP", "198.51.100.1"); got.Code != http.StatusOK {
			t.Fatal(i, got.Code)
		}
	}
	got := r.send(id, url.Values{"q-a": {"One too many"}, inputLater: {"1"}}, "X-Real-IP", "198.51.100.1")
	if got.Code != http.StatusTooManyRequests {
		t.Error("one more from a network:", got.Code)
	}
	has(t, "one more from a network", got.body, "20 unfinished answers a day", "One too many")
	r.exec(`INSERT INTO {prefix}_links (hash, installation_id, form_id, typed) SELECT n::text, $1, $2, '{}' FROM generate_series(1, $3::int) n`, r.in.ID, id, maxDraftsForm-maxDraftsNetwork-2)
	if got := later(url.Values{"q-a": {"The last"}}); got.Code != http.StatusOK {
		t.Error("the last of the day:", got.Code)
	}
	has(t, "one more for the form", later(url.Values{"q-a": {"One more"}}).body, "200 unfinished answers a day")

	// A link that somebody made up is not one to keep under.
	r.exec(`DELETE FROM {prefix}_links`)
	if token := later(url.Values{"q-a": {"x"}, inputDraft: {"p-easy"}}).privateIn(t); token == "p-easy" {
		t.Error(token)
	}
	r.exec(`UPDATE {prefix}_links SET saved_at = now() - interval '14 days'`)
	must(t, r.x.db.forgetOldLinks(t.Context()))
	if n := r.count(`SELECT count(*) FROM {prefix}_links`); n != 0 {
		t.Error("a draft is kept over 14 days")
	}
	mine := later(url.Values{"q-a": {"x"}, inputEmail: {lea}}).privateIn(t)
	r.run("ctoup_forms_delete", map[string]any{"email": lea})
	r.gone(mine)
	r.run("ctoup_forms_save", typedChange(map[string]any{"id": id, "closesAt": "2026-01-01T00:00:00Z"}))
	if got := r.visit("POST", "/"+id, url.Values{"q-a": {"x"}, inputLater: {"1"}}); got.Code != http.StatusGone {
		t.Error("a closed form keeps a draft:", got.Code)
	}
}
