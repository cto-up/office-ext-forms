package main

import (
	"context"
	_ "embed"
	"net/http"
	"strings"

	officeext "github.com/cto-up/office-ext-go"
)

const (
	// embedToken is the script of a website, on the organization's address, and
	// framedStart what the page it shows adds to that of a form.
	embedToken  = "embed"
	framedStart = "e-"
)

//go:embed embed.js
var embedJS string

//go:embed frame.js
var frameJS string

// frame is the page of a form within one of its author's sites.
type frame struct {
	Form  string
	Sites []string
}

type frameKey struct{}

// inFrame says for answer whose sites may show the page of id, a form or a
// private link.
func (s *service) inFrame(r *http.Request, in officeext.Installation, id string) *http.Request {
	f, err := s.formAt(r.Context(), link{in: in, id: id})
	if strings.HasPrefix(id, privateStart) {
		var p private
		p, err = s.db.link(r.Context(), in.ID, id)
		f = p.form
	}
	at := &frame{Form: f.ID, Sites: []string{}}
	if err == nil && f.Audience == toPublic {
		at.Sites = f.Sites
	}
	return r.WithContext(context.WithValue(r.Context(), frameKey{}, at))
}

func serveEmbed(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Type", "text/javascript; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cross-Origin-Resource-Policy", "cross-origin")
	h.Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(embedJS))
}
