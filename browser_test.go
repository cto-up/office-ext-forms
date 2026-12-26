package main

import (
	"cmp"
	"context"
	"encoding/json"
	"html/template"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"

	officeext "github.com/cto-up/office-ext-go"
	"github.com/cto-up/office-ext-go/officeexttest"
)

var site = template.Must(template.New("site").Parse(`<!doctype html><html lang="{{.Lang}}" style="color-scheme:{{.Scheme}}"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>A website</title>
<body style="margin:0;font:1rem/1.5 Georgia,serif"><header style="padding:2rem;background:#efe6d8;color:#222">The garden shop</header>
<main style="max-width:60rem;margin:0 auto;padding:1rem"><h1>Write to us</h1><p>We answer within two days.</p>
<script src="{{.Script}}" data-form="{{.Form}}" async></script>
<p id="after">Open from Monday to Saturday.</p></main></html>`))

// TestForTheBrowser is the service with a fake Office, for the tests of
// test/browser, which start it. FORMS_TEST_PORT is where.
func TestForTheBrowser(t *testing.T) {
	port := os.Getenv("FORMS_TEST_PORT")
	if port == "" {
		t.Skip("FORMS_TEST_PORT is not set: the tests of the browser start this one")
	}
	r := newRig(t)
	at := "127.0.0.1:" + port
	number, err := strconv.Atoi(port)
	must(t, err)
	// The same over https, for a website: it is localhost there, and Office 127.0.0.1.
	secure := "127.0.0.1:" + strconv.Itoa(number+1)
	r.office.Speaks("zoe", "fr")
	r.office.Speaks("luc", "fr")
	r.office.Knows("ben", "Ben Okafor", "ben@acme.example")
	r.office.Knows("dan", "Dan", "")
	r.office.Knows("luc", "Luc", "")
	var gone sync.Map
	r.office.Answer("office_delete_item", func(args json.RawMessage) (any, error) {
		var a struct{ ID string }
		_ = json.Unmarshal(args, &a)
		gone.Store(a.ID, true)
		return map[string]any{}, nil
	})
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() { _ = r.x.Work(ctx, r.all) }()

	mux := http.NewServeMux()
	public := "/public/" + r.in.ID
	mux.Handle(public+"/", http.StripPrefix(public, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.x.ServePublic(w, req, officeext.Installation{ID: r.in.ID})
	})))
	// As Office does.
	mux.HandleFunc("GET /go/forms/{form}", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		http.Redirect(w, req, public+"/"+req.PathValue("form"), http.StatusFound)
	})
	mux.HandleFunc("GET /site", func(w http.ResponseWriter, req *http.Request) {
		q := req.URL.Query()
		_ = site.Execute(w, map[string]string{"Lang": cmp.Or(q.Get("lang"), "en"), "Scheme": cmp.Or(q.Get("scheme"), "normal"), "Form": q.Get("form"), "Script": "https://" + secure + "/go/forms/embed"})
	})
	mux.HandleFunc("GET /ready", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("POST /run", func(w http.ResponseWriter, req *http.Request) {
		var a struct {
			Person, Command, Team, Meeting string
			Input                          map[string]any
		}
		_ = json.NewDecoder(req.Body).Decode(&a)
		r.look()
		if a.Meeting != "" {
			by := officeexttest.Person(a.Person)
			if who, guest := strings.CutPrefix(a.Person, "guest-"); guest {
				by = officeexttest.Guest(who)
			}
			run := r.in.RunInMeeting(by, a.Meeting, a.Team, a.Command, a.Input)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": run.Status(), "sentence": run.Sentence(), "data": run.Data()})
			return
		}
		run := r.in.RunOnPage(officeexttest.Person(a.Person), cmp.Or(a.Team, team), a.Command, a.Input)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": run.Status(), "sentence": run.Sentence(), "data": run.Data()})
	})
	mux.HandleFunc("POST /pick", func(w http.ResponseWriter, req *http.Request) {
		var a struct {
			Person, Name string
			Data         []byte
		}
		_ = json.NewDecoder(req.Body).Decode(&a)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": r.in.PickFile(officeexttest.Person(a.Person), a.Name, a.Data), "name": a.Name, "size": len(a.Data), "type": ""})
	})
	mux.HandleFunc("POST /board", func(_ http.ResponseWriter, req *http.Request) {
		fields := []field{}
		_ = json.NewDecoder(req.Body).Decode(&fields)
		r.board.Store(&fields)
	})
	var statuses sync.Map
	r.office.Answer("office_get_item", func(args json.RawMessage) (any, error) {
		var a struct{ ID string }
		_ = json.Unmarshal(args, &a)
		status, _ := statuses.Load(a.ID)
		return map[string]any{"id": a.ID, "status": status}, nil
	})
	mux.HandleFunc("POST /move", func(_ http.ResponseWriter, req *http.Request) {
		var a struct{ Card, Status string }
		_ = json.NewDecoder(req.Body).Decode(&a)
		statuses.Store(a.Card, a.Status)
		r.in.Event("item.moved", map[string]any{"id": a.Card, "teamId": team})
	})
	mux.HandleFunc("POST /panel", func(w http.ResponseWriter, req *http.Request) {
		var a struct {
			Person, Card string
			Ops          []officeext.Op
		}
		_ = json.NewDecoder(req.Body).Decode(&a)
		if len(a.Ops) > 0 {
			for _, c := range r.office.Cards() {
				if c.ID == a.Card {
					c.Panel(requestApp).Write(officeexttest.Person(a.Person), a.Ops...)
				}
			}
			r.in.Event("app.changed", map[string]any{"id": a.Card, "app": requestApp})
		}
		list, _ := r.all.List(req.Context())
		state, _ := list[0].Office.State(req.Context(), a.Card, requestApp)
		_ = json.NewEncoder(w).Encode(state)
	})
	mux.HandleFunc("GET /cards", func(w http.ResponseWriter, _ *http.Request) {
		out := []map[string]any{}
		for _, c := range r.office.Cards() {
			if _, is := gone.Load(c.ID); !is {
				files := []string{}
				for _, f := range c.Files() {
					files = append(files, f.Name)
				}
				out = append(out, map[string]any{"files": files, "id": c.ID, "title": c.Title(), "need": c.Field("need"), "text": c.Description(), "from": c.Field(fieldFrom), "who": c.Field(fieldPerson)})
			}
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	ln, err := net.Listen("tcp", at)
	must(t, err)
	srv := &http.Server{Handler: mux}
	https := httptest.NewUnstartedServer(mux)
	_ = https.Listener.Close()
	https.Listener, err = net.Listen("tcp", secure)
	must(t, err)
	https.StartTLS()
	defer https.Close()
	go func() { <-ctx.Done(); _ = srv.Close() }()
	_ = srv.Serve(ln)
}
