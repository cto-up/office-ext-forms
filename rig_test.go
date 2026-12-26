package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	officeext "github.com/cto-up/office-ext-go"
	"github.com/cto-up/office-ext-go/officeexttest"
	"github.com/jackc/pgx/v5"
)

const (
	testKey = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff" // gitleaks:allow
	team    = "team-1"
	lea     = "lea@example.com"
)

var (
	ana = officeexttest.Person("ana")
	png = must1(base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="))
)

func must1[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func openPostgres(t testing.TB) *officeext.PostgresStore {
	t.Helper()
	dsn := os.Getenv("OFFICE_EXT_TEST_DSN")
	if dsn == "" {
		t.Skip("OFFICE_EXT_TEST_DSN is not set")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	must(t, err)
	defer func() { _ = conn.Close(ctx) }()
	_, err = conn.Exec(ctx, `DO $$ DECLARE r record; BEGIN
		FOR r IN SELECT tablename FROM pg_tables WHERE schemaname = current_schema() AND tablename LIKE 'ctoup\_forms\_%' LOOP
			EXECUTE format('DROP TABLE %I CASCADE', r.tablename); END LOOP; END $$`)
	must(t, err)
	pg, err := officeext.OpenPostgres(ctx, officeext.PostgresConfig{URL: dsn, Key: testKey, Manifest: manifest, Migrations: migrations})
	must(t, err)
	t.Cleanup(pg.Close)
	return pg
}

// byHand has the tests make the cards when they say.
type byHand struct {
	*service
	all chan *officeext.Installations
}

func (b byHand) Work(ctx context.Context, all *officeext.Installations) error {
	b.service.all.Store(all)
	b.all <- all
	<-ctx.Done()
	return nil
}

type answers func(*http.Request) (*http.Response, error)

func (a answers) RoundTrip(r *http.Request) (*http.Response, error) { return a(r) }

// acme answers for the organization's logo.
func acme(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	switch r.URL.Path {
	case "/public-api/v1/tenant/pictures/logo":
		_, _ = w.Write(png)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
	return w.Result(), nil
}

type logs struct {
	mu sync.Mutex
	bytes.Buffer
}

func (l *logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.Buffer.Write(p)
}

func (l *logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.Buffer.String()
}

type rig struct {
	t      *testing.T
	x      *service
	pg     *officeext.PostgresStore
	office *officeexttest.Office
	in     *officeexttest.Installation
	all    *officeext.Installations
	board  *atomic.Pointer[[]field]
	seen   atomic.Pointer[[]boardCard]
	logs   *logs
}

var boardFields = []field{
	{Key: "need", Label: "What you need", Kind: kindText},
	{Key: "budget", Label: "Budget", Kind: kindNumber},
	{Key: "by", Label: "For when", Kind: kindDate},
	{Key: "kind", Label: "Kind of work", Kind: kindChoice, Choices: []choice{{"new", "New garden"}, {"care", "Care"}}},
	{Key: "days", Label: "Days that suit you", Kind: kindMultiChoice, Choices: []choice{{"mon", "Monday"}, {"tue", "Tuesday"}, {"wed", "Wednesday"}}},
	{Key: "terms", Label: "I am the owner", Kind: kindCheckbox},
	{Key: "who", Label: "Who follows", Kind: "people"},
	{Key: "score", Label: "Score", Kind: kindNumber, ReadOnly: true},
	{Key: fieldFrom, Label: "From (not checked)", Kind: kindText},
	{Key: fieldMessage, Label: "Message", Kind: kindText},
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{t: t, pg: openPostgres(t), board: &atomic.Pointer[[]field]{}, logs: &logs{}}
	r.board.Store(&boardFields)
	db, err := openStore(r.pg)
	must(t, err)
	logger := slog.New(slog.NewJSONHandler(r.logs, nil))
	r.x = newService(db, logger, []byte(testKey))
	r.x.client.Transport = answers(acme)
	r.x.places.ttl, r.x.minFill, r.x.retry = 0, 0, 0
	hand := byHand{r.x, make(chan *officeext.Installations, 1)}
	r.office = officeexttest.New(t, hand, "extension.json", officeexttest.WithStore(r.pg), officeexttest.WithLogger(logger))
	r.all = <-hand.all
	r.office.Answer("office_list_board_columns", func(json.RawMessage) (any, error) {
		return map[string]any{"columns": []column{{ID: "c1", Name: "To plan"}, {ID: "c2", Name: "", Done: true}}, "fields": *r.board.Load()}, nil
	})
	r.office.Answer("office_list_items", r.items)
	r.office.Answer("office_list_boards", func(json.RawMessage) (any, error) {
		return map[string]any{"boards": []map[string]any{{"teamId": nil, "name": "Private"}, {"teamId": team, "name": "Garden"}, {"teamId": "team-2", "name": "Sales"}}}, nil
	})
	r.in = r.office.Install(nil)
	return r
}

// look notes the cards there are, for items: a tool may not ask the fake Office
// for them while it answers.
func (r *rig) look() {
	all := []boardCard{}
	for _, c := range r.office.Cards() {
		from, _ := c.Field(fieldFrom).(string)
		who, _ := json.Marshal(c.Field(fieldPerson))
		all = append(all, boardCard{c.ID, "c1", "TODO", from, string(who)})
	}
	r.seen.Store(&all)
}

type boardCard struct {
	ID       string `json:"id"`
	ColumnID string `json:"columnId"`
	Status   string `json:"status"`
	from     string
	who      string
}

// items are the cards of some addresses, as they were at the last look.
func (r *rig) items(args json.RawMessage) (any, error) {
	var a struct{ Fields map[string][]string }
	_ = json.Unmarshal(args, &a)
	out := []boardCard{}
	if all := r.seen.Load(); all != nil {
		for _, c := range *all {
			if slices.Contains(a.Fields[fieldFrom], c.from) || slices.ContainsFunc(a.Fields[fieldPerson], func(id string) bool { return strings.Contains(c.who, `"`+id+`"`) }) {
				out = append(out, c)
			}
		}
	}
	return map[string]any{"items": out, "truncated": false}, nil
}

func (r *rig) run(key string, input map[string]any) *officeexttest.Run {
	r.t.Helper()
	return r.in.RunOnPage(ana, team, key, input)
}

func dataOf[T any](t *testing.T, run *officeexttest.Run) T {
	t.Helper()
	if run.Status() != officeexttest.Done {
		t.Fatalf("%s: %s", run.Status(), run.Sentence())
	}
	var out T
	must(t, json.Unmarshal(run.Data(), &out))
	return out
}

// of is a question that asks a field of the board, with its key as its id.
func of(key string, required bool) question {
	return question{ID: key, Kind: askField, Field: key, Required: required}
}

func typedChange(c map[string]any) map[string]any {
	return map[string]any{"change": string(must1(json.Marshal(c)))}
}

// newForm is the change that makes f.
func newForm(f form) map[string]any {
	c := map[string]any{"title": f.Title, "intro": f.Intro, "thanks": f.Thanks, "questions": f.Questions}
	if f.ID != "" {
		c["id"] = f.ID
	}
	return typedChange(c)
}

func (r *rig) made(questions ...question) savedForm {
	r.t.Helper()
	return dataOf[savedForm](r.t, r.run("ctoup_forms_save", newForm(form{Title: "Ask for a garden", Intro: "Tell us.\nWe call back.", Thanks: "We call you on Monday.", Questions: questions})))
}

// page is what a visitor gets.
type visited struct {
	*httptest.ResponseRecorder
	body string
}

func (r *rig) visit(method, path string, typed url.Values, headers ...string) visited {
	r.t.Helper()
	var body io.Reader
	if typed != nil {
		body = strings.NewReader(typed.Encode())
	}
	req := httptest.NewRequest(method, path, body)
	req.Header.Set("Accept-Language", "en-GB,en;q=0.9")
	if typed != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	r.x.ServePublic(w, req, officeext.Installation{ID: r.in.ID})
	return visited{w, w.Body.String()}
}

var tokenIn = regexp.MustCompile(`name="token" value="([^"]+)"`)

// send answers the form as a browser does: what it was shown, and typed.
func (r *rig) send(id string, typed url.Values, headers ...string) visited {
	r.t.Helper()
	shown := r.visit("GET", "/"+id, nil)
	m := tokenIn.FindStringSubmatch(shown.body)
	if m == nil {
		r.t.Fatalf("%d: no form is shown: %s", shown.Code, shown.body)
	}
	all := url.Values{inputToken: {m[1]}, inputTrap: {""}}
	for k, v := range typed {
		all[k] = v
	}
	return r.visit("POST", "/"+id, all, headers...)
}

// deliver makes the cards that wait.
func (r *rig) deliver() {
	r.t.Helper()
	for {
		n, err := r.x.deliver(context.Background(), r.all)
		must(r.t, err)
		told, err := r.x.tell(context.Background(), r.all)
		must(r.t, err)
		if n < atOnce && told < atOnce {
			r.look()
			return
		}
	}
}

func (r *rig) count(q string, args ...any) (n int) {
	r.t.Helper()
	must(r.t, r.pg.Pool().QueryRow(context.Background(), sql(q), args...).Scan(&n))
	return n
}

func (r *rig) exec(q string, args ...any) {
	r.t.Helper()
	_, err := r.pg.Pool().Exec(context.Background(), sql(q), args...)
	must(r.t, err)
}

func has(t *testing.T, where, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s has no %q:\n%s", where, want, text)
		}
	}
}

func hasNot(t *testing.T, where, text string, not ...string) {
	t.Helper()
	for _, n := range not {
		if strings.Contains(text, n) {
			t.Errorf("%s has %q:\n%s", where, n, text)
		}
	}
}

// eventually waits on a condition, for what works by itself.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for !ok() {
		select {
		case <-ctx.Done():
			t.Fatal(errors.New("never: " + what))
		case <-tick.C:
		}
	}
}

// now is the time of the database, which decides when a link ends.
func now(r *rig) (at time.Time) {
	r.t.Helper()
	must(r.t, r.pg.Pool().QueryRow(context.Background(), `SELECT now()`).Scan(&at))
	return at
}
