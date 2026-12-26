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
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	officeext "github.com/cto-up/office-ext-go"
)

const (
	// maxSent is a whole answer as a browser sends it, without its files, over
	// what a form takes: a text that is too long comes back to whoever typed it.
	maxSent = 1 << 20
	// maxBody leaves room for one file too many of the largest size, so that the
	// visitor reads why.
	maxBody = (maxFiles+1)*maxFile + maxSent
	// partCost is what each part counts for in maxSent, beside its text.
	partCost = 100
	// atOnceSent is how many answers with files this service reads at once.
	atOnceSent = 30
	// silence is how long a visitor may send nothing, and sendLimit all of it.
	silence   = 30 * time.Second
	sendLimit = 15 * time.Minute
	maxID     = 40
	markLast  = 7 * 24 * time.Hour
)

// link is the address a visitor opened: a form of one organization.
type link struct {
	in officeext.Installation
	id string
	// private is the token of the private link that opened it, if one did.
	private string
	// framed is a page in one of another site.
	framed bool
}

// path is on this service's own address.
func (l link) path() string {
	if l.framed {
		return "/public/" + l.in.ID + "/" + framedStart + l.id
	}
	return "/public/" + l.in.ID + "/" + l.id
}

// ServePublic answers people who are not signed in.
func (s *service) ServePublic(w http.ResponseWriter, r *http.Request, in officeext.Installation) {
	// The page's script sends the answer from there, and follows it to its thanks.
	w.Header().Set("Access-Control-Allow-Origin", "null")
	id, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	method := r.Method
	if method == http.MethodHead {
		method = http.MethodGet
	}
	if method == http.MethodGet && id == embedToken && rest == "" {
		serveEmbed(w)
		return
	}
	id, framed := strings.CutPrefix(id, framedStart)
	if framed {
		r = s.inFrame(r, in, id)
	}
	l := link{in: in, id: id, framed: framed}
	if strings.HasPrefix(id, privateStart) {
		s.private(w, r, l, method+" "+rest)
		return
	}
	switch method + " " + rest {
	case "GET ":
		s.show(w, r, l, private{})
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
// script reaches no cookie and no storage. Only the page for a frame is in one,
// of the sites that its author listed. It sends the answer itself, to its own address only.
func (s *service) answer(w http.ResponseWriter, r *http.Request, status int, p pageView) {
	p.Nonce, p.CSS, p.JS = rand.Text(), template.CSS(pageCSS), template.JS(pageJS)
	within := "'none'"
	if f, ok := r.Context().Value(frameKey{}).(*frame); ok {
		p.Frame, p.FrameJS = f, template.JS(frameJS)
		if len(f.Sites) > 0 {
			within = strings.Join(f.Sites, " ")
		}
	}
	html, err := draw("page", p)
	if err != nil {
		s.log.Error("a public page was not drawn", "error", err)
		http.Error(w, "Try again in a minute.", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", fmt.Sprintf("default-src 'none'; img-src 'self'; style-src 'nonce-%s'; script-src 'nonce-%s'; form-action 'self'; connect-src %s; base-uri 'none'; frame-ancestors %s; sandbox allow-forms allow-scripts", p.Nonce, p.Nonce, ownAddress(r), within))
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

var hostRe = regexp.MustCompile(`^[A-Za-z0-9.\[\]:-]+$`)

// ownAddress is this service's, for the page's script: Safari does not take a
// page without an origin to be at 'self'. In a policy, http is https too.
func ownAddress(r *http.Request) string {
	if !hostRe.MatchString(r.Host) {
		return "'self'"
	}
	return "'self' http://" + r.Host
}

// opened is a form somebody may answer, with whose it is.
type opened struct {
	form
	place
	brand
	w      words
	logo   template.URL
	framed bool
}

func (o opened) drawing() drawing {
	d := drawing{form: o.form, asks: o.asks(o.fields, o.w), org: o.Name, logo: o.logo, w: o.w}
	if o.Anonymous {
		d.promise = fmt.Sprintf(o.w.Anonymous, group)
	}
	return d
}

func (o opened) publicDrawing() drawing {
	d := o.drawing()
	d.action, d.later = o.path(o.ID), !o.Anonymous
	return d
}

// path is where a form, or a private link, is for the page that o is on.
func (o opened) path(id string) string { return link{in: o.in, id: id, framed: o.framed}.path() }

// find answers for itself, and false, when there is no form to show.
func (s *service) find(w http.ResponseWriter, r *http.Request, l link) (opened, bool) {
	o := opened{w: spoken(r.Header.Get("Accept-Language")), framed: l.framed}
	var err error
	if o.form, err = s.formAt(r.Context(), l); err == nil {
		if o.place, err = s.placeOf(r.Context(), o.installation, o.team); err == nil && o.in.ID != "" {
			o.brand = s.brandOf(r.Context(), o.in)
			if o.Logo != nil {
				o.logo = template.URL(l.path() + "/logo")
			}
		}
	}
	switch {
	case l.private != "" && (errors.Is(err, errNoForm) || err == nil && !o.open):
		s.gone(w, r)
		return o, false
	case errors.Is(err, errNoForm), err == nil && !o.open:
		s.answer(w, r, http.StatusNotFound, closedView(o.w, o.Name, o.logo))
		return o, false
	case err != nil:
		s.log.Warn("a form was not shown", "office", codeOf(err), "error", err)
		s.later(w, r, o)
		return o, false
	}
	return o, true
}

// findOpen is find for who comes to answer: a form for members is not for them.
func (s *service) findOpen(w http.ResponseWriter, r *http.Request, l link) (opened, bool) {
	o, ok := s.find(w, r, l)
	if ok && o.Audience != toPublic {
		s.answer(w, r, http.StatusForbidden, s.membersOnly(o))
		return o, false
	}
	return o, ok
}

func (s *service) later(w http.ResponseWriter, r *http.Request, o opened) {
	w.Header().Set("Retry-After", "60")
	s.answer(w, r, http.StatusServiceUnavailable, messageView(o.w.LaterTitle, o.w.Later, o.Name, o.logo, o.w))
}

// closed keeps what was typed on the page: its script says this over the form.
func (s *service) closed(w http.ResponseWriter, r *http.Request, o opened) {
	s.answer(w, r, http.StatusGone, o.closedPage())
}

// show draws the form of l, with the answers of draft if it holds some.
func (s *service) show(w http.ResponseWriter, r *http.Request, l link, draft private) {
	if o, ok := s.findOpen(w, r, l); ok {
		if shut, err := isClosed(r.Context(), s.db.pool, o.ID); err != nil {
			s.log.Error("the answers of a form were not counted", "error", err)
		} else if shut {
			s.closed(w, r, o)
			return
		}
		d := o.publicDrawing()
		d.token = s.mark(o.ID, time.Now())
		if d.typed = draft.typed; d.typed != nil {
			if d.saved = s.savedIn(r, o, l.private); d.saved == nil {
				s.gone(w, r)
				return
			}
			if d.notice = o.w.DraftBack; draft.version != o.Version {
				d.notice += " " + o.w.DraftChanged
			}
		}
		s.answer(w, r, http.StatusOK, d.view())
	}
}

func (s *service) sent(w http.ResponseWriter, r *http.Request, l link) {
	if o, ok := s.findOpen(w, r, l); ok {
		s.answer(w, r, http.StatusOK, sentView(o.form, o.Name, o.logo, l.path(), o.w))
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

// sent is an answer as it arrived.
type sent struct {
	typed url.Values
	// files are those of each question, by the name of its input.
	files map[string][]sentFile
	// noRoom says that some were not kept, for the ceiling of the organization.
	noRoom bool
}

func (t sent) ids() (out []string) {
	for _, all := range t.files {
		for _, f := range all {
			if f.ID != "" {
				out = append(out, f.ID)
			}
		}
	}
	return out
}

// says tells one answer from another, with token and names of files.
func (t sent) says() string {
	var names []string
	for input, all := range t.files {
		for _, f := range all {
			names = append(names, input, f.Name, strconv.FormatInt(f.Size, 10))
		}
	}
	slices.Sort(names)
	return t.typed.Encode() + strings.Join(names, "/")
}

// give has each question hold the files somebody sent for it.
func (t sent) give(asks []ask) {
	for i := range asks {
		asks[i].sent = t.files[asks[i].input]
	}
}

// slowBody lets a visitor take the time a large file needs, where the kit gives
// a request 15 seconds, and ends a sender who stopped.
type slowBody struct {
	io.ReadCloser
	on  *http.ResponseController
	end time.Time
}

func (b slowBody) Read(p []byte) (int, error) {
	at := time.Now().Add(silence)
	if at.After(b.end) {
		at = b.end
	}
	_ = b.on.SetReadDeadline(at)
	_ = b.on.SetWriteDeadline(at.Add(silence))
	return b.ReadCloser.Read(p)
}

var errBusy = errors.New("as many answers as this service reads at once")

// read takes what a browser sent. The files it says are kept, whatever err is.
func (s *service) read(w http.ResponseWriter, r *http.Request, o opened, asks []ask) (t sent, err error) {
	parts, err := r.MultipartReader()
	if errors.Is(err, http.ErrNotMultipart) {
		r.Body = http.MaxBytesReader(w, r.Body, maxSent)
		err = r.ParseForm()
		return sent{typed: r.PostForm}, err
	}
	if err != nil {
		return t, err
	}
	select {
	case s.sending <- struct{}{}:
		defer func() { <-s.sending }()
	default:
		return t, errBusy
	}
	t = sent{typed: url.Values{}, files: map[string][]sentFile{}}
	left := maxSent
	for {
		p, err := parts.NextPart()
		if errors.Is(err, io.EOF) {
			return t, nil
		}
		if err != nil {
			return t, err
		}
		name := p.FormName()
		if i := slices.IndexFunc(asks, func(q ask) bool { return q.as == askFile && q.input == name }); i >= 0 {
			if p.FileName() == "" {
				continue
			}
			f := sentFile{Name: nameOf(p.FileName(), fileType{})}
			if len(t.files[name]) < asks[i].most && !t.noRoom {
				f, err = s.keepFile(r.Context(), o.form, asks[i], p.FileName(), p, o.w)
				if t.noRoom = errors.Is(err, errNoRoom); err != nil && !t.noRoom {
					return t, err
				}
			}
			t.files[name] = append(t.files[name], f)
			left -= partCost
		} else {
			value, err := io.ReadAll(io.LimitReader(p, int64(max(left, 0))+1))
			if err != nil {
				return t, err
			}
			left -= len(name) + len(value) + partCost
			t.typed.Add(name, string(value))
		}
		if left < 0 {
			return t, &http.MaxBytesError{Limit: maxSent}
		}
	}
}

func (s *service) receive(w http.ResponseWriter, r *http.Request, l link) {
	if r.ContentLength > maxBody {
		w.Header().Set("Connection", "close")
		words := spoken(r.Header.Get("Accept-Language"))
		s.answer(w, r, http.StatusRequestEntityTooLarge, messageView(words.TooLargeTitle, fmt.Sprintf(words.FilesLarge, maxFiles, words.size(maxFile)), "", "", words))
		return
	}
	r.Body = http.MaxBytesReader(w, slowBody{r.Body, http.NewResponseController(w), time.Now().Add(sendLimit)}, maxBody)
	o, ok := s.findOpen(w, r, l)
	if !ok {
		return
	}
	d := o.publicDrawing()
	t, err := s.read(w, r, o, d.asks)
	// joined are those of the questions that were asked.
	var joined []string
	defer func() {
		s.forgetFiles(r.Context(), slices.DeleteFunc(t.ids(), func(id string) bool { return slices.Contains(joined, id) })...)
	}()
	if err != nil {
		s.unread(w, r, o, err)
		return
	}
	d.typed, d.saved = t.typed, s.savedIn(r, o, t.typed.Get(inputDraft))
	if t.typed.Has(inputLater) && !o.Anonymous {
		s.keepDraft(w, r, o, d)
		return
	}
	t.give(d.asks)
	status, count := http.StatusUnprocessableEntity, ""
	if t.noRoom {
		status, count, d.problem = http.StatusServiceUnavailable, refusedRoom, o.w.NoRoom
	} else if d.token, d.problem = s.robot(o.ID, d.typed, o.w); d.problem != "" {
		count = refusedRobot
	} else if d.problem = o.turned(d.typed); d.problem == "" {
		var a answer
		if a, d.wrong, d.problem = readAnswer(d.typed, d.asks, o.w); len(d.wrong) == 0 && d.problem == "" {
			private := ""
			if o.followed() {
				private = s.linkFor(t)
			}
			kept, err := s.keep(r.Context(), o.form, visit{
				link: private, draft: t.typed.Get(inputDraft), key: s.sign("answer", t.says()), sender: s.sign("sender", strings.ToLower(a.Email)), network: s.sign("network", network(r)), answer: a,
			})
			var over overError
			switch {
			case err == nil:
				if kept {
					joined = a.files
				}
				s.work()
				if kept && o.Destination == toAnswers && !o.Anonymous {
					s.tellPage(r.Context(), o.in, o.team)
				}
				if private != "" {
					l.id = private
				}
				http.Redirect(w, r, l.path()+"/sent", http.StatusSeeOther)
				return
			case errors.Is(err, errClosed):
				s.closed(w, r, o)
				if err := s.db.refuse(r.Context(), o.form, refusedClosed); err != nil {
					s.log.Error("a refusal was not counted", "error", err)
				}
				return
			case errors.Is(err, errTurned):
				d.problem = o.w.Turned
			case errors.As(err, &over):
				status, count = http.StatusTooManyRequests, over.reason
				w.Header().Set("Retry-After", strconv.Itoa(int(over.wait.Seconds())+1))
				d.problem = o.w.over(over)
			default:
				s.log.Error("an answer was not kept", "error", err)
				s.later(w, r, o)
				return
			}
		}
	}
	if count != "" {
		if err := s.db.refuse(r.Context(), o.form, count); err != nil {
			s.log.Error("a refusal was not counted", "error", err)
		}
	}
	s.answer(w, r, status, d.view())
}

// unread answers for what did not arrive.
func (s *service) unread(w http.ResponseWriter, r *http.Request, o opened, err error) {
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		says := fmt.Sprintf(o.w.TooLarge, maxSent>>10)
		if tooLarge.Limit == maxBody {
			says = fmt.Sprintf(o.w.FilesLarge, maxFiles, o.w.size(maxFile))
		}
		s.answer(w, r, http.StatusRequestEntityTooLarge, messageView(o.w.TooLargeTitle, says, o.Name, o.logo, o.w))
	case errors.Is(err, errBusy):
		s.later(w, r, o)
	default:
		s.log.Warn("an answer did not arrive whole", "error", err)
		s.answer(w, r, http.StatusBadRequest, messageView(o.w.LaterTitle, o.w.Later, o.Name, o.logo, o.w))
	}
}

// mark is in each form that is shown: it says when, and nobody else can write one.
func (s *service) mark(form string, at time.Time) string {
	begun := strconv.FormatInt(at.UnixMilli(), 36)
	nonce := rand.Text()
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
