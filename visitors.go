package main

import (
	"compress/gzip"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	officeext "github.com/cto-up/office-ext-go"
)

const (
	// maxSent is a whole answer as a browser sends it, over what a form takes:
	// a text that is too long comes back to whoever typed it.
	maxSent  = 1 << 20
	maxID    = 40
	markLast = 7 * 24 * time.Hour
)

// link is the address a visitor opened: a form of one organization.
type link struct {
	in officeext.Installation
	id string
}

// path is that of the form, on this service's own address.
func (l link) path() string { return "/public/" + l.in.ID + "/" + l.id }

// ServePublic answers people who are not signed in.
func (s *service) ServePublic(w http.ResponseWriter, r *http.Request, in officeext.Installation) {
	id, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	l, method := link{in, id}, r.Method
	if method == http.MethodHead {
		method = http.MethodGet
	}
	switch method + " " + rest {
	case "GET ":
		s.show(w, r, l)
	case "POST ":
		s.receive(w, r, l)
	case "GET sent":
		s.sent(w, r, l)
	case "GET logo":
		s.logo(w, r, l)
	default:
		s.answer(w, r, http.StatusNotFound, closedView(spoken(r.Header.Get("Accept-Language")), "", ""))
	}
}

// formAt is the form of a link, which opens those of its own organization only.
func (s *service) formAt(ctx context.Context, l link) (form, error) {
	if len(l.id) > maxID {
		return form{}, errNoForm
	}
	f, err := s.db.public(ctx, l.id)
	if err == nil && f.installation != l.in.ID {
		return form{}, errNoForm
	}
	return f, err
}

func closedView(w words, org string, logo template.URL) pageView {
	return messageView(w.ClosedTitle, w.Closed, org, logo, w)
}

// answer writes a page. It runs without the origin of its address, so its
// script reaches no cookie and no storage, and it is in no other site's frame.
func (s *service) answer(w http.ResponseWriter, r *http.Request, status int, p pageView) {
	p.Nonce, p.CSS, p.JS = rand.Text(), template.CSS(pageCSS), template.JS(pageJS)
	html, err := draw("page", p)
	if err != nil {
		s.log.Error("a public page was not drawn", "error", err)
		http.Error(w, "Try again in a minute.", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", fmt.Sprintf("default-src 'none'; img-src 'self'; style-src 'nonce-%s'; script-src 'nonce-%s'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'; sandbox allow-forms allow-scripts", p.Nonce, p.Nonce))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Robots-Tag", "noindex")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Vary", "Accept-Language, Accept-Encoding")
	// Not no-store: a browser would then forget what was typed when somebody goes back.
	h.Set("Cache-Control", "private, no-cache")
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, html)
		return
	}
	h.Set("Content-Encoding", "gzip")
	w.WriteHeader(status)
	zip := gzip.NewWriter(w)
	_, _ = io.WriteString(zip, html)
	_ = zip.Close()
}

// opened is a form somebody may answer, with whose it is.
type opened struct {
	form
	place
	brand
	w    words
	logo template.URL
}

func (o opened) drawing() drawing {
	return drawing{form: o.form, asks: o.form.asks(o.place.fields, o.w), org: o.brand.Name, logo: o.logo, w: o.w}
}

// find answers for itself, and false, when there is no form to show.
func (s *service) find(w http.ResponseWriter, r *http.Request, l link) (opened, bool) {
	o := opened{w: spoken(r.Header.Get("Accept-Language"))}
	var err error
	if o.form, err = s.formAt(r.Context(), l); err == nil {
		if o.place, err = s.placeOf(r.Context(), o.form.installation, o.form.team); err == nil && o.place.in.ID != "" {
			o.brand = s.brandOf(r.Context(), o.place.in)
			if o.brand.Logo != nil {
				o.logo = template.URL(l.path() + "/logo")
			}
		}
	}
	switch {
	case errors.Is(err, errNoForm), err == nil && !o.place.open:
		s.answer(w, r, http.StatusNotFound, closedView(o.w, o.brand.Name, o.logo))
		return o, false
	case err != nil:
		s.log.Warn("a form was not shown", "office", codeOf(err), "error", err)
		w.Header().Set("Retry-After", "60")
		s.answer(w, r, http.StatusServiceUnavailable, messageView(o.w.LaterTitle, o.w.Later, o.brand.Name, o.logo, o.w))
		return o, false
	}
	return o, true
}

func (s *service) show(w http.ResponseWriter, r *http.Request, l link) {
	if o, ok := s.find(w, r, l); ok {
		d := o.drawing()
		d.token = s.mark(o.form.ID, time.Now())
		s.answer(w, r, http.StatusOK, d.view())
	}
}

func (s *service) sent(w http.ResponseWriter, r *http.Request, l link) {
	if o, ok := s.find(w, r, l); ok {
		s.answer(w, r, http.StatusOK, sentView(o.form, o.brand.Name, o.logo, l.path(), o.w))
	}
}

func (s *service) logo(w http.ResponseWriter, r *http.Request, l link) {
	f, err := s.formAt(r.Context(), l)
	var p place
	if err == nil {
		p, err = s.placeOf(r.Context(), f.installation, f.team)
	}
	b := brand{}
	if err == nil && p.in.ID != "" {
		b = s.brandOf(r.Context(), p.in)
	}
	if b.Logo == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", b.LogoType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=600")
	_, _ = w.Write(b.Logo)
}

func (s *service) receive(w http.ResponseWriter, r *http.Request, l link) {
	r.Body = http.MaxBytesReader(w, r.Body, maxSent)
	err := r.ParseForm()
	o, ok := s.find(w, r, l)
	if !ok {
		return
	}
	if err != nil {
		status, p := http.StatusBadRequest, messageView(o.w.LaterTitle, o.w.Later, o.brand.Name, o.logo, o.w)
		if tooLarge := (*http.MaxBytesError)(nil); errors.As(err, &tooLarge) {
			status, p = http.StatusRequestEntityTooLarge, messageView(o.w.TooLargeTitle, fmt.Sprintf(o.w.TooLarge, maxSent>>10), o.brand.Name, o.logo, o.w)
		}
		s.answer(w, r, status, p)
		return
	}
	d := o.drawing()
	d.typed, d.token = r.PostForm, r.PostForm.Get(inputToken)
	status, count := http.StatusUnprocessableEntity, ""
	if d.token, d.problem = s.robot(o.form.ID, d.typed, o.w); d.problem != "" {
		count = refusedRobot
	} else {
		var a answer
		if a, d.wrong, d.problem = readAnswer(d.typed, d.asks, o.w); len(d.wrong) == 0 && d.problem == "" {
			err := s.db.take(r.Context(), o.form, visit{
				key: s.sign("answer", d.typed.Encode()), sender: s.sign("sender", strings.ToLower(a.Email)), network: s.sign("network", network(r)), answer: a,
			})
			var over overError
			switch {
			case err == nil:
				s.work()
				http.Redirect(w, r, l.path()+"/sent", http.StatusSeeOther)
				return
			case !errors.As(err, &over):
				s.log.Error("an answer was not kept", "error", err)
				w.Header().Set("Retry-After", "60")
				s.answer(w, r, http.StatusServiceUnavailable, messageView(o.w.LaterTitle, o.w.Later, o.brand.Name, o.logo, o.w))
				return
			}
			status, count = http.StatusTooManyRequests, over.reason
			w.Header().Set("Retry-After", strconv.Itoa(int(over.wait.Seconds())+1))
			says := map[string]string{refusedEmail: o.w.ByEmail, refusedNetwork: o.w.ByNetwork, refusedDay: o.w.ByDay}[over.reason]
			d.problem = fmt.Sprintf(says, over.most, o.w.in(over.wait))
		}
	}
	if count != "" {
		if err := s.db.refuse(r.Context(), o.form, count); err != nil {
			s.log.Error("a refusal was not counted", "error", err)
		}
	}
	s.answer(w, r, status, d.view())
}

// mark is in each form that is shown: it says when, and nobody else can write one.
func (s *service) mark(form string, at time.Time) string {
	begun := strconv.FormatInt(at.UnixMilli(), 36)
	nonce := rand.Text()[:16]
	return begun + "." + nonce + "." + s.sign("mark", form, begun, nonce)
}

// robot says why an answer looks like a robot's, in words for a person whose
// browser did it, and the mark to send next. Nothing asks another service.
func (s *service) robot(form string, typed url.Values, w words) (mark, why string) {
	mark = typed.Get(inputToken)
	begun, rest, _ := strings.Cut(mark, ".")
	nonce, signature, _ := strings.Cut(rest, ".")
	at, err := strconv.ParseInt(begun, 36, 64)
	age := time.Since(time.UnixMilli(at))
	if err != nil || signature != s.sign("mark", form, begun, nonce) || age > markLast {
		return s.mark(form, time.Now()), w.TooFast
	}
	if typed.Get(inputTrap) != "" {
		return mark, w.TrapFilled
	}
	if age < s.minFill {
		return mark, w.TooFast
	}
	return mark, ""
}

// network is the visitor's address, as the web server before this service says
// it. One of IPv6 is that of a whole network, as people get one.
func network(r *http.Request) string {
	at := r.Header.Get("X-Real-IP")
	if at == "" {
		at, _, _ = net.SplitHostPort(r.RemoteAddr)
	}
	ip := net.ParseIP(at)
	if ip == nil || ip.To4() != nil {
		return at
	}
	return ip.Mask(net.CIDRMask(64, 128)).String()
}
