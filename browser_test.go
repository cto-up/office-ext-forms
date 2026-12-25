package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"testing"

	officeext "github.com/cto-up/office-ext-go"
	"github.com/cto-up/office-ext-go/officeexttest"
)

// TestForTheBrowser is the service with a fake Office, for the tests of
// test/browser, which start it. FORMS_TEST_PORT is where.
func TestForTheBrowser(t *testing.T) {
	port := os.Getenv("FORMS_TEST_PORT")
	if port == "" {
		t.Skip("FORMS_TEST_PORT is not set: the tests of the browser start this one")
	}
	r := newRig(t)
	at := "127.0.0.1:" + port
	r.office.Speaks("zoe", "fr")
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
	// As a server that gives the page the origin of its address, for the tests of
	// what a browser keeps.
	mux.Handle("/stored/", http.StripPrefix("/stored", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.x.ServePublic(withOrigin{w}, req, officeext.Installation{ID: r.in.ID})
	})))
	// As Office does.
	mux.HandleFunc("GET /go/forms/{form}", func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, public+"/"+req.PathValue("form"), http.StatusFound)
	})
	mux.HandleFunc("GET /ready", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("POST /run", func(w http.ResponseWriter, req *http.Request) {
		var a struct {
			Person, Command string
			Input           map[string]any
		}
		_ = json.NewDecoder(req.Body).Decode(&a)
		run := r.in.RunOnPage(officeexttest.Person(a.Person), team, a.Command, a.Input)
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
	mux.HandleFunc("GET /cards", func(w http.ResponseWriter, _ *http.Request) {
		out := []map[string]any{}
		for _, c := range r.office.Cards() {
			if _, is := gone.Load(c.ID); !is {
				files := []string{}
				for _, f := range c.Files() {
					files = append(files, f.Name)
				}
				out = append(out, map[string]any{"files": files, "id": c.ID, "title": c.Title(), "need": c.Field("need"), "text": c.Description(), "from": c.Field(fieldFrom)})
			}
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	ln, err := net.Listen("tcp", at)
	must(t, err)
	srv := &http.Server{Handler: mux}
	go func() { <-ctx.Done(); _ = srv.Close() }()
	_ = srv.Serve(ln)
}

type withOrigin struct{ http.ResponseWriter }

func (w withOrigin) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w withOrigin) WriteHeader(status int) {
	h := w.Header()
	h.Set("Content-Security-Policy", h.Get("Content-Security-Policy")+" allow-same-origin")
	w.ResponseWriter.WriteHeader(status)
}
