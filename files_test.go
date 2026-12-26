package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	officeext "github.com/cto-up/office-ext-go"
	"github.com/cto-up/office-ext-go/officeexttest"
)

type given struct {
	input, name string
	data        []byte
}

// sendWith answers the form with files, as a browser does.
func (r *rig) sendWith(id string, typed url.Values, files ...given) visited {
	r.t.Helper()
	m := tokenIn.FindStringSubmatch(r.visit("GET", "/"+id, nil).body)
	if m == nil {
		r.t.Fatal("no form is shown")
	}
	var body bytes.Buffer
	parts := multipart.NewWriter(&body)
	for _, f := range files {
		p := must1(parts.CreateFormFile(f.input, f.name))
		_ = must1(p.Write(f.data))
	}
	for name, values := range typed {
		for _, v := range values {
			must(r.t, parts.WriteField(name, v))
		}
	}
	must(r.t, parts.WriteField(inputToken, m[1]))
	must(r.t, parts.Close())
	req := httptest.NewRequest("POST", "/"+id, &body)
	req.Header.Set("Content-Type", parts.FormDataContentType())
	w := httptest.NewRecorder()
	r.x.ServePublic(w, req, officeext.Installation{ID: r.in.ID})
	return visited{w, w.Body.String()}
}

func (r *rig) join() {
	r.t.Helper()
	for {
		some, err := r.x.giveFiles(context.Background(), r.all)
		must(r.t, err)
		if !some {
			return
		}
	}
}

func pdf(size int) []byte {
	return append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("x"), size-9)...)
}

func archive(names ...string) []byte {
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, n := range names {
		_ = must1(must1(z.Create(n)).Write([]byte("x")))
	}
	if err := z.Close(); err != nil {
		panic(err)
	}
	return out.Bytes()
}

func plans(most float64, accept ...string) question {
	return question{ID: "plan", Kind: askFile, Label: "Your plans", Max: &most, Accept: accept}
}

const kept = `SELECT count(*) FROM {prefix}_files`

func TestFilesGoToTheCard(t *testing.T) {
	r := newRig(t)
	id := r.made(plans(2)).Form.ID
	large := pdf(maxFile)
	large[pieceSize], large[maxFile-1] = 'a', 'z'
	if got := r.sendWith(id, url.Values{inputEmail: {lea}}, given{"q-plan", `C:\homes\plan.pdf`, large}, given{"q-plan", "photo", png}); got.Code != http.StatusSeeOther {
		t.Fatal(got.Code, got.body)
	}
	r.deliver()
	c := r.office.Cards()[0]
	has(t, "the card", c.Description(), "Your plans\n> plan.pdf (25 MB)\n> photo.png (0.1 MB)")
	counts := func() counts { return dataOf[openForm](t, r.run("ctoup_forms_open", map[string]any{"id": id})).Counts }
	if n := counts(); n.Waiting != 0 || n.Files != 1 {
		t.Errorf("%+v", n)
	}
	if run := r.run("ctoup_forms_delete", map[string]any{"id": id}); run.Status() != officeexttest.Failed {
		t.Error("a form was deleted with files that are nowhere else")
	}
	r.join()
	files := c.Files()
	if len(files) != 2 || files[0].Name != "plan.pdf" || !bytes.Equal(files[0].Data, large) || files[1].Name != "photo.png" || !bytes.Equal(files[1].Data, png) {
		t.Fatalf("%d files", len(files))
	}
	if n := r.count(kept) + r.count(`SELECT count(*) FROM {prefix}_file_pieces`) + r.count(`SELECT count(*) FROM {prefix}_answers WHERE told IS NOT NULL`); n != 0 || counts().Files != 0 {
		t.Error("what the card has is still kept here:", n)
	}
	for _, path := range []string{"/files", "/plan.pdf", "/q-plan"} {
		if got := r.visit("GET", "/"+id+path, nil); got.Code != http.StatusNotFound {
			t.Error("the form's address answers for a file:", path, got.Code)
		}
	}
}

func TestAFileIsToldByItsBytes(t *testing.T) {
	for _, c := range []struct {
		name  string
		data  []byte
		takes []string
		want  string
	}{
		{"a.pdf", pdf(20), usualFiles, "a.pdf"},
		{"a.pdf", []byte("MZ\x90\x00\x03\x00\x00\x00"), fileKinds, ""},
		{"a.png", []byte("\x7fELF\x02\x01\x01\x00"), fileKinds, ""},
		{"a.txt", []byte("#!/bin/sh\nrm -rf /"), fileKinds, ""},
		{"a.pdf", []byte("<!doctype html><script>alert(1)</script>"), fileKinds, ""},
		{"a.svg", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`), fileKinds, ""},
		{"run.bat", []byte("del *.*"), usualFiles, "run.bat.txt"},
		{"a.jar", archive("META-INF/MANIFEST.MF", "A.class"), fileKinds, ""},
		{"a.apk", archive("AndroidManifest.xml"), fileKinds, ""},
		{"a.docx", archive("word/document.xml"), usualFiles, "a.docx"},
		{"a.zip", archive("word/document.xml"), usualFiles, "a.zip.docx"},
		{"a.docx", archive("word/document.xml", "word/vbaProject.bin"), fileKinds, ""},
		{"a.xlsx", archive("xl/workbook.xml"), usualFiles, "a.xlsx"},
		{"a.xlsx", archive("photo.png"), usualFiles, ""},
		{"a.zip", archive("photo.png"), fileKinds, "a.zip"},
		{"a.zip", []byte("PK\x03\x04 not an archive"), fileKinds, ""},
		{"a.png", png, []string{filePDF}, ""},
		{"a.csv", []byte("a;b\n1;2"), []string{fileSheet}, "a.csv"},
	} {
		sniffed, typ, ok := told(c.data)
		if ok && sniffed == zipped {
			typ, ok = toldByIndex(bytes.NewReader(c.data), int64(len(c.data)))
		}
		takes := false
		for _, k := range typ.kinds {
			takes = takes || strings.Contains(strings.Join(c.takes, " "), k)
		}
		got := ""
		if ok && takes {
			got = nameOf(c.name, typ)
		}
		if got != c.want {
			t.Errorf("%s of %.20q for %v: %q, not %q", c.name, c.data, c.takes, got, c.want)
		}
	}
	many := make([]string, 60_000)
	for i := range many {
		many[i] = "a"
	}
	bomb := archive(many...)
	if _, ok := toldByIndex(bytes.NewReader(bomb), int64(len(bomb))); ok {
		t.Error("a list of files without end was read")
	}
}

func TestWhatIsWrongWithAFileIsSaid(t *testing.T) {
	r := newRig(t)
	long := strings.Repeat("é", maxFileName-4)
	one, two := r.made(plans(1), question{ID: "say", Kind: askShort, Label: "Say"}).Form.ID, r.made(plans(2)).Form.ID
	for _, c := range []struct {
		name, form string
		files      []given
		says       string
	}{
		{"over the size", one, []given{{"q-plan", "a.pdf", pdf(maxFile + 1)}}, "“a.pdf” is 25.1 MB; the limit is 25 MB. Give a smaller one."},
		{"far over", one, []given{{"q-plan", "a.exe", append([]byte("MZ\x90\x00"), make([]byte, 30<<20)...)}}, "“a.exe” is 30.1 MB; the limit is 25 MB."},
		{"a program", one, []given{{"q-plan", "a.pdf", []byte("MZ\x90\x00\x03\x00\x00\x00")}}, "“a.pdf” is not of a kind this form takes. It takes images, PDF, documents (Word, text), spreadsheets (Excel, CSV)."},
		{"empty", one, []given{{"q-plan", "a.pdf", nil}}, "“a.pdf” is empty."},
		{"a long name", one, []given{{"q-plan", long + "a.pdf", pdf(20)}}, "181 characters; the limit is 180. Take off 1."},
		{"one too many", two, []given{{"q-plan", "a.pdf", pdf(20)}, {"q-plan", "b.pdf", pdf(20)}, {"q-plan", "c.pdf", pdf(20)}}, "You gave 3 files; the limit is 2. Remove 1."},
	} {
		got := r.sendWith(c.form, url.Values{"q-say": {"Kept <b>"}, inputEmail: {lea}}, c.files...)
		if got.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d", c.name, got.Code)
		}
		has(t, c.name, got.body, c.says, `value="lea@example.com"`, english.PickAgain)
		if c.form == one {
			has(t, c.name, got.body, `value="Kept &lt;b&gt;"`)
		}
	}
	if n := r.count(kept); n != 0 {
		t.Errorf("%d files of refused answers are kept", n)
	}
	if got := r.sendWith(one, url.Values{inputEmail: {lea}}, given{"q-plan", long + ".pdf", pdf(20)}, given{"q-other", "a.pdf", pdf(20)}); got.Code != http.StatusSeeOther {
		t.Error("a name at the limit was refused:", got.Code)
	}
	if n := r.count(kept); n != 1 {
		t.Errorf("%d files", n)
	}
}

func TestAnAnswerWithFilesHasALimitInAll(t *testing.T) {
	r := newRig(t)
	id := r.made(plans(1)).Form.ID
	if got := r.sendWith(id, url.Values{"q-x": {strings.Repeat("a", maxSent)}}); got.Code != http.StatusRequestEntityTooLarge {
		t.Error(got.Code)
	}
	half := make([]byte, maxFile)
	files := []given{}
	for range maxFiles + 2 {
		files = append(files, given{"q-plan", "a", half})
	}
	got := r.sendWith(id, nil, files...)
	if got.Code != http.StatusRequestEntityTooLarge {
		t.Error(got.Code)
	}
	has(t, "the page", got.body, "5 files at most, of 25 MB each")
	// A sender who says no length is stopped on the way.
	req := httptest.NewRequest("POST", "/"+id, io.MultiReader(strings.NewReader("--x\r\nContent-Disposition: form-data; name=\"q-plan\"; filename=\"a\"\r\n\r\n"), io.LimitReader(rand.Reader, maxBody)))
	req.ContentLength = -1
	req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	w := httptest.NewRecorder()
	r.x.ServePublic(w, req, officeext.Installation{ID: r.in.ID})
	if w.Code == http.StatusSeeOther || w.Code == http.StatusOK {
		t.Error(w.Code)
	}
	if n := r.count(kept); n != 0 {
		t.Errorf("%d files stay", n)
	}
	for range atOnceSent {
		r.x.sending <- struct{}{}
	}
	if got := r.sendWith(id, url.Values{inputEmail: {lea}}); got.Code != http.StatusServiceUnavailable || got.Header().Get("Retry-After") == "" {
		t.Error(got.Code)
	}
}

func TestFilesThatWaitHaveACeiling(t *testing.T) {
	r := newRig(t)
	id := r.made(plans(1), question{ID: "say", Kind: askShort, Label: "Say"}).Form.ID
	r.x.db.filesWaiting = 1000
	send := func(size int) visited {
		return r.sendWith(id, url.Values{"q-say": {"Kept"}, inputEmail: {lea}}, given{"q-plan", "a.pdf", pdf(size)})
	}
	if got := send(1000); got.Code != http.StatusSeeOther {
		t.Fatal("at the ceiling:", got.Code)
	}
	got := send(20)
	if got.Code != http.StatusServiceUnavailable {
		t.Error("over the ceiling:", got.Code)
	}
	has(t, "the page", got.body, english.NoRoom, `value="Kept"`)
	if got := r.sendWith(id, url.Values{inputEmail: {lea}}); got.Code != http.StatusSeeOther {
		t.Error("an answer without a file:", got.Code)
	}
	other := r.office.Install(nil)
	mine := r.in
	r.in = other
	id = dataOf[savedForm](t, r.run("ctoup_forms_save", newForm(form{Title: "B", Questions: []question{plans(1)}}))).Form.ID
	if got := send(1000); got.Code != http.StatusSeeOther {
		t.Error("another organization:", got.Code)
	}
	r.in = mine
	r.deliver()
	r.join()
	if n := r.count(kept); n != 0 {
		t.Errorf("%d files", n)
	}
	if n := r.count(`SELECT n FROM {prefix}_refused WHERE reason = 'room'`); n != 1 {
		t.Error("the refusal is not counted")
	}
}

func TestAFileWaitsForOffice(t *testing.T) {
	r := newRig(t)
	id := r.made(plans(2)).Form.ID
	r.sendWith(id, url.Values{inputEmail: {lea}}, given{"q-plan", "a.pdf", pdf(20)}, given{"q-plan", "b.pdf", pdf(30)})
	r.deliver()
	calls := 0
	r.office.Answer("office_add_item_file", func(json.RawMessage) (any, error) {
		if calls++; calls == 1 {
			return map[string]string{}, nil
		}
		return nil, errors.New("storage_full: no")
	})
	if some, err := r.x.giveFiles(context.Background(), r.all); !some || err != nil {
		t.Fatal(some, err)
	}
	// The first is on its card, and is not given twice.
	if n := r.count(kept); n != 1 {
		t.Errorf("%d files wait", n)
	}
	r.exec(`UPDATE {prefix}_files SET arrived_at = now() - interval '29 days'`)
	must(t, r.x.db.forgetOldFiles(context.Background()))
	if n := r.count(kept); n != 1 {
		t.Error("it was erased before its time")
	}
	r.exec(`UPDATE {prefix}_files SET arrived_at = now() - interval '31 days'`)
	must(t, r.x.db.forgetOldFiles(context.Background()))
	c := dataOf[openForm](t, r.run("ctoup_forms_open", map[string]any{"id": id})).Counts
	if n := r.count(kept); n != 0 || c.Files != 0 || c.Refused[refusedFile] != 1 {
		t.Errorf("%d files, %+v", n, c)
	}

	r.sendWith(id, url.Values{inputEmail: {lea}}, given{"q-plan", "a.pdf", pdf(20)})
	r.deliver()
	r.office.Answer("office_add_item_file", func(json.RawMessage) (any, error) { return nil, errors.New("not_found: no such card") })
	r.join()
	if n := r.count(kept); n != 0 {
		t.Error("the file of a card somebody deleted is kept")
	}
}

func TestTheFileOfAHiddenQuestionIsErased(t *testing.T) {
	r := newRig(t)
	q := plans(1)
	q.Show = when(false, rule{"urgent", ruleIs, "yes"})
	id := r.made(urgent(q)...).Form.ID
	if got := r.sendWith(id, url.Values{"q-urgent": {"no"}, inputEmail: {lea}}, given{"q-plan", "a.pdf", pdf(20)}); got.Code != http.StatusSeeOther {
		t.Fatal(got.Code)
	}
	if n := r.count(kept); n != 0 {
		t.Error("it is kept")
	}
}

func TestFilesOfAFormHaveLimits(t *testing.T) {
	refusedOver(t, "files a question", maxFiles, func(n int) form { return form{Questions: []question{plans(float64(n))}} })
	refusedOver(t, "files an answer", maxFiles, func(n int) form {
		f := form{}
		for i := range n {
			f.Questions = append(f.Questions, question{ID: "f" + itoa(i), Kind: askFile})
		}
		return f
	})
	for _, accept := range [][]string{{"program"}, {fileZip, fileZip}} {
		f := form{Questions: []question{plans(1, accept...)}}
		if f.check(nil, form{}) == nil {
			t.Error(accept, "was taken")
		}
	}
}

func TestTryWithAFile(t *testing.T) {
	r := newRig(t)
	id := r.made(plans(1)).Form.ID
	try := func(data []byte) tried {
		file := r.in.PickFile(ana, "plan.pdf", data)
		typed := string(must1(json.Marshal(url.Values{"q-plan": {file}, inputEmail: {lea}})))
		return dataOf[tried](t, r.run("ctoup_forms_send", map[string]any{"test": true, "id": id, "answers": typed, "files": []string{file}}))
	}
	if got := try([]byte("MZ\x90\x00")); got.Card != nil || !strings.Contains(got.Page, "not of a kind") {
		t.Errorf("%+v", got)
	}
	large := pdf(4 << 20)
	if got := try(large); got.Card == nil || got.Card.Values[1].Text != "plan.pdf (4 MB)" {
		t.Fatalf("%+v", got)
	}
	r.join()
	if files := r.office.Cards()[0].Files(); len(files) != 1 || !bytes.Equal(files[0].Data, large) {
		t.Errorf("%d files", len(files))
	}
	if n := r.count(kept); n != 0 {
		t.Errorf("%d files stay", n)
	}
}

func TestAFileWhoseVisitorLeftIsErased(t *testing.T) {
	r := newRig(t)
	f := must1(r.x.db.public(context.Background(), r.made().Form.ID))
	for range 2 {
		_ = must1(r.x.db.addFile(context.Background(), f))
	}
	r.exec(`UPDATE {prefix}_files SET arrived_at = now() - interval '61 minutes' WHERE n = 1`)
	must(t, r.x.db.forgetOldFiles(context.Background()))
	if n := r.count(kept); n != 1 {
		t.Errorf("%d files", n)
	}
}

// The kit gives a request 15 seconds; a large file from a phone needs minutes.
func TestAFileMayTakeItsTime(t *testing.T) {
	r := newRig(t)
	id := r.made(plans(1)).Form.ID
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.x.ServePublic(w, req, officeext.Installation{ID: r.in.ID})
	}))
	srv.Config.ReadTimeout, srv.Config.WriteTimeout = 50*time.Millisecond, 50*time.Millisecond
	srv.Start()
	defer srv.Close()
	m := tokenIn.FindStringSubmatch(r.visit("GET", "/"+id, nil).body)
	body, to := io.Pipe()
	parts := multipart.NewWriter(to)
	go func() {
		_ = parts.WriteField(inputToken, m[1])
		_ = parts.WriteField(inputEmail, lea)
		file, _ := parts.CreateFormFile("q-plan", "plan.pdf")
		_, _ = file.Write(pdf(pieceSize))
		<-time.After(3 * srv.Config.ReadTimeout)
		_, _ = file.Write(pdf(pieceSize))
		_ = parts.Close()
		_ = to.Close()
	}()
	client := srv.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := client.Post(srv.URL+"/"+id, parts.FormDataContentType(), body)
	must(t, err)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Error(res.StatusCode)
	}
}
