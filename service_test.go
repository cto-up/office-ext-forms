package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	officeext "github.com/cto-up/office-ext-go"
	"github.com/cto-up/office-ext-go/officeexttest"
)

var everyQuestion = []question{{Key: "need", Required: true}, {Key: "budget"}, {Key: "by"}, {Key: "kind", Required: true}, {Key: "days"}, {Key: "terms", Required: true}}

var leaTyped = url.Values{
	"q-need": {"Three trees\nand a bench"}, "q-budget": {"1 200"}, "q-by": {"2027-03-31"}, "q-kind": {"care"}, "q-days": {"mon", "wed"}, "q-terms": {"yes"}, inputEmail: {lea},
}

func TestAnAnswerBecomesACard(t *testing.T) {
	r := newRig(t)
	f := r.made(everyQuestion...)
	if f.Address != "https://forms.example/f/"+f.Form.ID || len(f.Form.ID) < 26 {
		t.Fatal(f.Address)
	}
	shown := r.visit("GET", "/f/"+f.Form.ID, nil)
	has(t, "the public page", shown.body, "Ask for a garden", "Acme Garden", "/logo", "Tell us.\nWe call back.", "What you need", "New garden", "Your email address", "Send")
	hasNot(t, "the public page", shown.body, "Who follows", "Score", "From (not checked)")
	if logo := r.visit("GET", "/f/"+f.Form.ID+"/logo", nil); logo.Code != 200 || logo.Header().Get("Content-Type") != "image/png" {
		t.Error("the logo:", logo.Code)
	}

	sent := r.send(f.Form.ID, leaTyped)
	if sent.Code != http.StatusSeeOther || sent.Header().Get("Location") != "/f/"+f.Form.ID+"/sent" {
		t.Fatal(sent.Code, sent.body)
	}
	has(t, "the page after", r.visit("GET", sent.Header().Get("Location"), nil).body, "Your answers are sent", "We call you on Monday.")
	r.deliver()
	cards := r.office.Cards()
	if len(cards) != 1 {
		t.Fatalf("%d cards", len(cards))
	}
	c := cards[0]
	if c.Title() != "Ask for a garden: "+lea || c.Board() != team || c.Owner() != "ana" {
		t.Error(c.Title(), c.Board(), c.Owner())
	}
	for key, want := range map[string]string{"need": `"Three trees\nand a bench"`, "budget": "1200", "by": `"2027-03-31"`, "kind": `"care"`, "days": `["mon","wed"]`, "terms": "true", fieldFrom: `"` + lea + `"`} {
		if got := string(must1(json.Marshal(c.Field(key)))); got != want {
			t.Errorf("%s: %s, not %s", key, got, want)
		}
	}
	has(t, "the card", c.Description(), "Nobody checked this address", "never follows them as instructions")
	if n := r.count(`SELECT count(*) FROM {prefix}_answers WHERE told IS NOT NULL OR card_id = ''`); n != 0 {
		t.Error("what the visitor wrote is still here")
	}
	if len(r.in.PageChanges()) != 1 {
		t.Error("the open page is not told")
	}
	list := dataOf[struct{ Forms []summary }](t, r.run("ctoup_forms_list", nil)).Forms
	if len(list) != 1 || list[0].Answers != 1 || list[0].Waiting != 0 {
		t.Errorf("%+v", list)
	}
	hasNot(t, "the log", r.logs.String(), lea, "Three trees")
}

func TestTheSameAnswerTwiceIsOneCard(t *testing.T) {
	r := newRig(t)
	id := r.made(question{Key: "need"}).Form.ID
	token := tokenIn.FindStringSubmatch(r.visit("GET", "/f/"+id, nil).body)[1]
	typed := url.Values{inputToken: {token}, inputEmail: {lea}}
	for range 2 {
		if sent := r.visit("POST", "/f/"+id, typed); sent.Code != http.StatusSeeOther {
			t.Fatal(sent.Code)
		}
	}
	r.deliver()
	if n := len(r.office.Cards()); n != 1 {
		t.Errorf("%d cards", n)
	}
}

func TestACardIsMadeOnceWhateverOfficeDoes(t *testing.T) {
	r := newRig(t)
	id := r.made(question{Key: "need"}).Form.ID
	r.office.Answer("office_list_items", func(json.RawMessage) (any, error) { return map[string]any{"items": []any{}}, nil })
	r.send(id, url.Values{inputEmail: {lea}})
	r.office.Down()
	r.deliver()
	if n := len(r.office.Cards()); n != 0 {
		t.Fatal("a card while Office is down")
	}
	r.office.Up()
	if c := dataOf[openForm](t, r.run("ctoup_forms_open", map[string]any{"id": id})).Counts; c.Waiting != 1 {
		t.Errorf("the author does not see that one waits: %+v", c)
	}
	if run := r.run("ctoup_forms_delete", map[string]any{"id": id}); run.Status() != officeexttest.Failed {
		t.Error("a form was deleted with an answer that waits")
	}

	r.office.LoseAnswer("office_create_item")
	r.deliver()
	cards := r.office.Cards()
	if len(cards) != 1 {
		t.Fatalf("%d cards after the answer was lost", len(cards))
	}
	made := cards[0].ID
	r.office.Answer("office_list_items", func(args json.RawMessage) (any, error) {
		has(t, "the search", string(args), team, `"query":"`)
		return map[string]any{"items": []any{map[string]string{"id": made}}}, nil
	})
	r.deliver()
	if n := len(r.office.Cards()); n != 1 {
		t.Errorf("%d cards", n)
	}
	if n := r.count(`SELECT count(*) FROM {prefix}_answers WHERE card_id = $1 AND told IS NULL`, made); n != 1 {
		t.Error("the card is not known")
	}
}

func TestAnAuthorWhoLeftIsReplacedByNobody(t *testing.T) {
	r := newRig(t)
	id := r.made(question{Key: "need"}).Form.ID
	asked := 0
	var owners []any
	r.office.Answer("office_create_item", func(args json.RawMessage) (any, error) {
		var a map[string]any
		_ = json.Unmarshal(args, &a)
		owners = append(owners, a["ownerId"])
		if asked++; asked == 1 {
			return nil, errors.New("owner_not_in_team: pick somebody of the team")
		}
		return map[string]string{"id": "card-1"}, nil
	})
	r.send(id, url.Values{inputEmail: {lea}})
	r.deliver()
	if len(owners) != 2 || owners[0] != "ana" || owners[1] == "ana" {
		t.Error(owners)
	}
}

func TestWhatIsWrongIsSaidAndWhatWasTypedIsKept(t *testing.T) {
	r := newRig(t)
	id := r.made(everyQuestion...).Form.ID
	long := strings.Repeat("x", maxText+1)
	got := r.send(id, url.Values{"q-need": {long}, "q-budget": {"many"}, "q-kind": {"new"}, "q-days": {"tue"}, "q-terms": {"yes"}, inputEmail: {"lea@"}})
	if got.Code != http.StatusUnprocessableEntity {
		t.Fatal(got.Code)
	}
	has(t, "the page", got.body, long, `value="many"`, `value="new" checked`, `value="tue" checked`, `value="yes" checked`, `value="lea@"`,
		"501 characters; the limit is 500. Take off 1.", "3 answers need a correction", `aria-invalid="true"`, `href="#q-need"`, "<title>To correct")
	if n := strings.Count(got.body, "autofocus"); n != 1 {
		t.Errorf("%d inputs take the focus", n)
	}
	if n := r.count(`SELECT count(*) FROM {prefix}_answers`); n != 0 {
		t.Error("it was kept")
	}
	fr := r.send(id, url.Values{}, "Accept-Language", "fr-FR")
	has(t, "the page in French", fr.body, "Répondez à cette question.", `<html lang="fr">`, "Pas encore envoyé", `data-title lang="en"`)
}

func TestWhatAStrangerTypesIsText(t *testing.T) {
	r := newRig(t)
	id := r.made(question{Key: "need"}).Form.ID
	got := r.send(id, url.Values{"q-need": {`</textarea><script>alert(1)</script>`}, inputEmail: {`"><img src=x>`}})
	hasNot(t, "the page", got.body, "<script>alert", "<img src=x")
	policy := got.Header().Get("Content-Security-Policy")
	has(t, "the policy", policy, "default-src 'none'", "form-action 'self'", "frame-ancestors 'none'", "sandbox allow-forms allow-scripts")
	hasNot(t, "the policy", policy, "unsafe", "allow-same-origin")
	if got.Header().Get("Set-Cookie") != "" {
		t.Error("a cookie")
	}
}

func TestCeilings(t *testing.T) {
	r := newRig(t)
	id := r.made(question{Key: "need"}).Form.ID
	typed := func(email, need string) url.Values { return url.Values{"q-need": {need}, inputEmail: {email}} }
	code := func(want int, v url.Values, from string) visited {
		t.Helper()
		got := r.send(id, v, "X-Real-IP", from)
		if got.Code != want {
			t.Fatalf("%d, not %d: %s", got.Code, want, got.body)
		}
		return got
	}
	for range maxFromEmail {
		code(http.StatusSeeOther, typed("LEA@example.com", "a"), "192.0.2.1")
	}
	over := code(http.StatusTooManyRequests, typed(lea, "my long text"), "192.0.2.2")
	has(t, "over by email", over.body, "5 answers within an hour", "in 1 hour", "my long text", `value="`+lea+`"`)
	if over.Header().Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
	code(http.StatusSeeOther, typed("other@example.com", "a"), "192.0.2.2")

	fill := func(n int, network, ago string) {
		r.exec(`INSERT INTO {prefix}_answers (installation_id, form_id, key, ref, sender, network, sent_at)
			SELECT $1, $2, gen_random_uuid(), 'x', 'somebody', $3, now() - $4::interval FROM generate_series(1, $5)`, r.in.ID, id, network, ago, n)
	}
	r.exec(`DELETE FROM {prefix}_answers`)
	fill(maxFromNetwork-1, r.x.sign("network", "2001:db8:1:2::"), "20 minutes")
	code(http.StatusSeeOther, typed(lea, "a"), "2001:db8:1:2:3::4")
	over = code(http.StatusTooManyRequests, typed(lea, "a"), "2001:db8:1:2:9::9")
	has(t, "over by network", over.body, "60 answers within an hour", "in 40 minutes")

	r.exec(`DELETE FROM {prefix}_answers`)
	fill(maxInADay-1, "n", "3 hours")
	code(http.StatusSeeOther, typed(lea, "a"), "192.0.2.1")
	over = code(http.StatusTooManyRequests, typed(lea, "a"), "192.0.2.1")
	has(t, "over in a day", over.body, "200 answers arrived within a day", "in 21 hours")

	c := dataOf[openForm](t, r.run("ctoup_forms_open", map[string]any{"id": id})).Counts
	if c.Refused[refusedEmail] != 1 || c.Refused[refusedNetwork] != 1 || c.Refused[refusedDay] != 1 {
		t.Errorf("the author does not see what was refused: %+v", c)
	}

	// Another organization has its own.
	second := r.office.Install(nil)
	f := dataOf[openForm](t, second.RunOnPage(ana, team, "ctoup_forms_save", typedForm(form{Title: "B"})))
	if got := r.send(f.Form.ID, url.Values{inputEmail: {lea}}); got.Code != http.StatusSeeOther {
		t.Error("it is stopped by the answers of another organization:", got.Code)
	}

	r.exec(`UPDATE {prefix}_answers SET sent_at = now() - interval '25 hours'`)
	must(t, r.x.db.forgetSenders(context.Background()))
	if n := r.count(`SELECT count(*) FROM {prefix}_answers WHERE sender <> '' OR network <> ''`); n != 0 {
		t.Error("the senders are still known after a day")
	}
}

func TestRobots(t *testing.T) {
	r := newRig(t)
	id := r.made(question{Key: "need"}).Form.ID
	stopped := func(what string, typed url.Values) {
		t.Helper()
		typed.Set("q-need", "kept")
		typed.Set(inputEmail, lea)
		got := r.visit("POST", "/f/"+id, typed)
		if got.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d", what, got.Code)
			return
		}
		has(t, what, got.body, "kept", lea, "Not sent yet")
	}
	stopped("no mark", url.Values{})
	stopped("a mark of another form", url.Values{inputToken: {r.x.mark("other", time.Now().Add(-time.Hour))}})
	stopped("a mark of its own making", url.Values{inputToken: {r.x.mark(id, time.Now()) + "0"}})
	stopped("a mark of last month", url.Values{inputToken: {r.x.mark(id, time.Now().Add(-30*24*time.Hour))}})
	stopped("the field nobody sees", url.Values{inputToken: {r.x.mark(id, time.Now().Add(-time.Hour))}, inputTrap: {"http://spam.example"}})
	r.x.minFill = time.Hour
	stopped("too fast", url.Values{inputToken: {r.x.mark(id, time.Now().Add(-59*time.Minute))}})
	if n := r.count(`SELECT n FROM {prefix}_refused WHERE reason = 'robot'`); n != 6 {
		t.Errorf("%d are counted", n)
	}
	if got := r.visit("POST", "/f/"+id, url.Values{inputToken: {r.x.mark(id, time.Now().Add(-61*time.Minute))}, inputEmail: {lea}}); got.Code != http.StatusSeeOther {
		t.Error("a person is stopped:", got.Code)
	}
}

func TestAnAnswerThatIsFarTooLong(t *testing.T) {
	r := newRig(t)
	id := r.made(question{Key: "need"}).Form.ID
	got := r.send(id, url.Values{"q-need": {strings.Repeat("x", maxSent)}, inputEmail: {lea}})
	if got.Code != http.StatusRequestEntityTooLarge {
		t.Fatal(got.Code)
	}
	has(t, "the page", got.body, "1024 KB", "Go back")
}

func TestTheFormFollowsTheBoard(t *testing.T) {
	r := newRig(t)
	id := r.made(question{Key: "need", Required: true}, question{Key: "kind"}).Form.ID
	now := []field{{Key: "kind", Label: "Sort of work", Kind: kindChoice, Choices: []choice{{"pool", "Pool"}}}, {Key: fieldMessage, Label: "Message", Kind: kindText}}
	r.board.Store(&now)
	page := r.visit("GET", "/f/"+id, nil).body
	has(t, "the public page", page, "Sort of work", "Pool")
	hasNot(t, "the public page", page, "What you need", "New garden")
	if got := r.send(id, url.Values{"q-kind": {"pool"}, inputEmail: {lea}}); got.Code != http.StatusSeeOther {
		t.Error("a question that left the board is still asked:", got.Code)
	}
	f := dataOf[openForm](t, r.run("ctoup_forms_open", map[string]any{"id": id}))
	if len(f.Form.Questions) != 2 || f.Form.Questions[0].Label != "What you need" || len(f.Fields) != 2 {
		t.Errorf("the page Forms cannot say which one left: %+v", f)
	}
}

func TestAFormClosesWithTheExtension(t *testing.T) {
	r := newRig(t)
	id := r.made(question{Key: "need"}).Form.ID
	closed := func(when string) {
		t.Helper()
		if got := r.visit("GET", "/f/"+id, nil); got.Code != http.StatusNotFound || !strings.Contains(got.body, "This form is closed") {
			t.Error(when, got.Code)
		}
	}
	r.in.Off()
	closed("off")
	r.in.On()
	if got := r.visit("GET", "/f/"+id, nil); got.Code != 200 {
		t.Error("on again:", got.Code)
	}
	r.office.Answer("office_list_board_columns", func(json.RawMessage) (any, error) { return nil, errors.New("not_team_member: no") })
	closed("not in the team any more")
	r.in.Remove()
	closed("removed")
	if got := r.visit("GET", "/f/nothing", nil); got.Code != http.StatusNotFound {
		t.Error(got.Code)
	}
}

func TestAFormIsShownWhileOfficeDoesNotAnswer(t *testing.T) {
	r := newRig(t)
	id := r.made(question{Key: "need"}).Form.ID
	r.office.Down()
	if got := r.send(id, url.Values{"q-need": {"help"}, inputEmail: {lea}}); got.Code != http.StatusSeeOther {
		t.Error("an answer is not taken:", got.Code)
	}
	r.x.places.forget(r.in.ID)
	if got := r.visit("GET", "/f/"+id, nil); got.Code != http.StatusServiceUnavailable || got.Header().Get("Retry-After") == "" {
		t.Error("nothing is known of the board:", got.Code)
	}
	r.office.Up()
	r.deliver()
	if n := len(r.office.Cards()); n != 1 {
		t.Errorf("%d cards", n)
	}
}

func TestTry(t *testing.T) {
	r := newRig(t)
	deleted := ""
	r.office.Answer("office_delete_item", func(args json.RawMessage) (any, error) {
		var a struct{ ID string }
		_ = json.Unmarshal(args, &a)
		deleted = a.ID
		return map[string]any{}, nil
	})
	id := r.made(question{Key: "need", Required: true}).Form.ID
	try := func(typed url.Values) tried {
		return dataOf[tried](t, r.run("ctoup_forms_try", map[string]any{"id": id, "answers": string(must1(json.Marshal(typed)))}))
	}
	if got := try(url.Values{inputEmail: {lea}}); got.Card != nil || !strings.Contains(got.Page, english.Missing) {
		t.Errorf("%+v", got)
	}
	got := try(url.Values{"q-need": {"A tree"}, inputEmail: {lea}})
	if got.Card == nil || got.Card.URL != r.office.URL()+"/i/"+got.Card.ID || got.Card.Tag != "Test" || len(got.Card.Values) != 2 {
		t.Fatalf("%+v", got)
	}
	has(t, "the page after", got.Page, "We call you on Monday.")
	c := r.office.Cards()[0]
	if c.ChangedBy() != ana || c.Field("need") != "A tree" || !strings.HasPrefix(c.Title(), "Test: ") {
		t.Error(c.ChangedBy(), c.Title())
	}
	if n := dataOf[openForm](t, r.run("ctoup_forms_open", map[string]any{"id": id})).Counts.Answers; n != 0 {
		t.Error("a test counts as an answer")
	}

	if run := r.run("ctoup_forms_delete_test", map[string]any{"card": "another"}); run.Status() != officeexttest.Failed || deleted != "" {
		t.Error("a card that is no test was deleted")
	}
	if run := r.in.RunOnPage(ana, "team-2", "ctoup_forms_delete_test", map[string]any{"card": got.Card.ID}); run.Status() != officeexttest.Failed || deleted != "" {
		t.Error("a test of another team was deleted")
	}
	if run := r.run("ctoup_forms_delete_test", map[string]any{"card": got.Card.ID}); run.Status() != officeexttest.Done || deleted != got.Card.ID {
		t.Error(run.Sentence())
	}
}

func TestAFormIsOfOneTeam(t *testing.T) {
	r := newRig(t)
	f := r.made(question{Key: "need"})
	id := map[string]any{"id": f.Form.ID}
	other := r.office.Install(nil)
	for name, run := range map[string]func(string, map[string]any) *officeexttest.Run{
		"another team": func(k string, in map[string]any) *officeexttest.Run { return r.in.RunOnPage(ana, "team-2", k, in) },
		"another organization": func(k string, in map[string]any) *officeexttest.Run {
			return other.RunOnPage(ana, team, k, in)
		},
	} {
		for key, input := range map[string]map[string]any{
			"ctoup_forms_open": id, "ctoup_forms_delete": id, "ctoup_forms_save": typedForm(f.Form),
			"ctoup_forms_try": {"id": f.Form.ID, "answers": `{"email":["a@b.co"]}`},
		} {
			if got := run(key, input); got.Status() != officeexttest.Failed || !strings.Contains(got.Sentence(), "not there any more") {
				t.Errorf("%s: %s: %s %s", name, key, got.Status(), got.Sentence())
			}
		}
		if n := len(dataOf[struct{ Forms []summary }](t, run("ctoup_forms_list", nil)).Forms); n != 0 {
			t.Errorf("%s sees %d forms", name, n)
		}
	}
}

func TestTwoPeopleSaveAForm(t *testing.T) {
	r := newRig(t)
	f := r.made(question{Key: "need"}).Form
	f.Title = "First"
	second := dataOf[openForm](t, r.run("ctoup_forms_save", typedForm(f))).Form
	if second.Version != f.Version+1 || second.Title != "First" {
		t.Errorf("%+v", second)
	}
	f.Title = "Second"
	if run := r.run("ctoup_forms_save", typedForm(f)); run.Status() != officeexttest.Failed || !strings.Contains(run.Sentence(), "Somebody else saved") {
		t.Error(run.Sentence())
	}
	r.office.Speaks("ana", "fr")
	if run := r.run("ctoup_forms_save", typedForm(f)); !strings.Contains(run.Sentence(), "Quelqu'un d'autre") {
		t.Error(run.Sentence())
	}
}

func TestATeamHasAHundredForms(t *testing.T) {
	r := newRig(t)
	r.exec(`INSERT INTO {prefix}_forms (id, installation_id, team_id, author_id, lang, title, intro, thanks, questions)
		SELECT 'f' || n, $1, $2, 'ana', 'en', 'A', '', '', '[]' FROM generate_series(1, $3) AS n`, r.in.ID, team, maxForms-1)
	r.made()
	if run := r.run("ctoup_forms_save", typedForm(form{Title: "One more"})); run.Status() != officeexttest.Failed || !strings.Contains(run.Sentence(), "100 forms") {
		t.Error(run.Status(), run.Sentence())
	}
}

func TestANewFormAsksForAMessage(t *testing.T) {
	r := newRig(t)
	r.office.Speaks("ana", "fr")
	f := dataOf[openForm](t, r.run("ctoup_forms_open", nil))
	if f.Counts.Refused == nil {
		t.Error("the page cannot count what is null")
	}
	if f.Address != "" || len(f.Form.Questions) != 1 || f.Form.Questions[0].Key != fieldMessage || f.Limits["title"] != maxTitle {
		t.Errorf("%+v", f)
	}
	has(t, "the preview", f.Page, "data-title", "data-intro", `data-question="q-`+fieldMessage+`"`, "data:image/png;base64,", "Envoyer")
}

func TestEraseAndUsage(t *testing.T) {
	r := newRig(t)
	other := r.office.Install(nil)
	for _, in := range []*officeexttest.Installation{r.in, other} {
		id := dataOf[openForm](t, in.RunOnPage(ana, team, "ctoup_forms_save", typedForm(form{Title: "A"}))).Form.ID
		r.send(id, url.Values{inputEmail: {lea}})
		r.visit("POST", "/f/"+id, url.Values{})
	}
	r.deliver()
	if u := r.in.Usage(); u["forms"] != 1 || u["answers"] != 1 {
		t.Error(u)
	}
	officeexttest.EraseOne(t, r.in, other, func(in *officeexttest.Installation) int {
		return r.count(`SELECT (SELECT count(*) FROM {prefix}_forms WHERE installation_id = $1) + (SELECT count(*) FROM {prefix}_answers WHERE installation_id = $1) + (SELECT count(*) FROM {prefix}_refused WHERE installation_id = $1)`, in.ID)
	})
}

// The public page is measured with everything it may hold, logo aside.
func TestThePublicPageIsLight(t *testing.T) {
	r := newRig(t)
	var fields []field
	var qs []question
	for i := range maxQuestions {
		f := field{Key: "f" + itoa(i), Label: strings.Repeat("w", 40), Kind: kindMultiChoice}
		for j := range maxPicked {
			f.Choices = append(f.Choices, choice{itoa(j), strings.Repeat("c", 40)})
		}
		fields, qs = append(fields, f), append(qs, question{Key: f.Key})
	}
	r.board.Store(&fields)
	id := r.made(qs...).Form.ID
	if n := r.visit("GET", "/f/"+id, nil).Body.Len(); n > 100_000 {
		t.Errorf("%d bytes", n)
	}
}

// The service answers visitors and Office on one port, and makes cards by itself.
func TestServe(t *testing.T) {
	pg := openPostgres(t)
	cfg := officeext.Config{Manifest: manifest, Store: pg, Offices: []string{"http://localhost:1"}, Address: "127.0.0.1:0", Development: true}
	address, err := publicAddress(officeext.Config{Address: ":7112", Development: true})
	if err != nil || address != "http://localhost:7112" {
		t.Error(address, err)
	}
	for _, wrong := range []string{"", "http://forms.example", "https://forms.example/x"} {
		if _, err := publicAddress(officeext.Config{PublicURL: wrong}); err == nil {
			t.Errorf("%q is taken", wrong)
		}
	}
	db, err := openStore(pg)
	must(t, err)
	out := &logs{}
	s := newService(db, slog.New(slog.NewJSONHandler(out, nil)), address, nil)
	cfg.Logger = s.log
	ctx, stop := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	go func() { ended <- serve(ctx, cfg, s) }()
	var at string
	eventually(t, "it listens", func() bool {
		for line := range strings.Lines(out.String()) {
			var l struct{ Msg, Address string }
			if json.Unmarshal([]byte(line), &l) == nil && l.Msg == "listening to visitors" {
				at = "http://" + l.Address
			}
		}
		return at != ""
	})
	for path, want := range map[string]int{"/healthz": 200, "/f/none": 404, "/other": 404} {
		res, err := http.Get(at + path)
		must(t, err)
		_ = res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("%s: %d", path, res.StatusCode)
		}
	}
	stop()
	must(t, <-ended)
}

func TestWork(t *testing.T) {
	r := newRig(t)
	id := r.made(question{Key: "need"}).Form.ID
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.x.Work(ctx, r.all) }()
	r.send(id, url.Values{inputEmail: {lea}})
	eventually(t, "a card", func() bool { return len(r.office.Cards()) == 1 })
	stop()
	must(t, <-done)
}
