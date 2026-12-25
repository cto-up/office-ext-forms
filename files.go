package main

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	officeext "github.com/cto-up/office-ext-go"
)

const (
	// maxFiles is for one answer, and maxFile for one file: what a card takes.
	maxFiles    = 5
	maxFile     = officeext.MaxFileBytes
	maxFileName = 180
	// maxFilesWaiting is what the files that wait for their card may weigh, for
	// one organization.
	maxFilesWaiting = 500 << 20
	// maxZipIndex is how much of an archive's list of files is read.
	maxZipIndex = 2 << 20
	pieceSize   = 512 << 10
	// fileLast is how long a file waits for its card at most.
	fileLast = 30 * 24 * time.Hour
	// fileLease is when the files of an answer may be taken again: whoever took
	// them died. The kit gives up on a file after two minutes.
	fileLease = 15 * time.Minute
)

// The kinds of files an author picks from.
const (
	fileImage    = "image"
	filePDF      = "pdf"
	fileDocument = "document"
	fileSheet    = "sheet"
	fileZip      = "zip"
)

var (
	fileKinds = []string{fileImage, filePDF, fileDocument, fileSheet, fileZip}
	// usualFiles are what a question takes until its author says otherwise.
	usualFiles = fileKinds[:4]
)

// fileType is what the bytes of a file say, with the kinds it is of and the ends
// its name may have, the usual one first.
type fileType struct {
	kinds, ends []string
}

const zipped = "application/zip"

var (
	fileTypes = map[string]fileType{
		"image/png":       {[]string{fileImage}, []string{".png"}},
		"image/jpeg":      {[]string{fileImage}, []string{".jpg", ".jpeg"}},
		"image/webp":      {[]string{fileImage}, []string{".webp"}},
		"image/gif":       {[]string{fileImage}, []string{".gif"}},
		"application/pdf": {[]string{filePDF}, []string{".pdf"}},
		"text/plain":      {[]string{fileDocument, fileSheet}, []string{".txt", ".md", ".csv"}},
		zipped:            {[]string{fileZip}, []string{".zip"}},
	}
	wordFile  = fileType{[]string{fileDocument}, []string{".docx"}}
	excelFile = fileType{[]string{fileSheet}, []string{".xlsx"}}
)

// endsOf is for the browser's picker. With the types of pictures, a phone gives
// a JPEG of its own kind of photo.
func endsOf(kinds []string) string {
	ends := map[string][]string{
		fileImage: {".png", ".jpg", ".jpeg", ".webp", ".gif", "image/png", "image/jpeg", "image/webp", "image/gif"}, filePDF: {".pdf", "application/pdf"},
		fileDocument: {".docx", ".txt", ".md"}, fileSheet: {".xlsx", ".csv"}, fileZip: {".zip"},
	}
	var out []string
	for _, k := range kinds {
		out = append(out, ends[k]...)
	}
	return strings.Join(out, ",")
}

// sentFile is one somebody gave: kept, or wrong for a reason.
type sentFile struct {
	ID    string
	Name  string
	Size  int64
	wrong string
}

// megabytes never says less than it is.
func megabytes(n int64) string {
	return strconv.FormatFloat(math.Ceil(float64(n)*10/(1<<20))/10, 'f', -1, 64)
}

func (w words) size(n int64) string {
	size := megabytes(n)
	if w.Lang == "fr" {
		size = strings.Replace(size, ".", ",", 1)
	}
	return size
}

func (w words) kindsOf(kinds []string) string {
	var names []string
	for _, k := range kinds {
		names = append(names, w.FileKinds[k])
	}
	return strings.Join(names, ", ")
}

func (w words) fileHint(q ask) string {
	if q.most == 1 {
		return fmt.Sprintf(w.OneFile, w.size(maxFile), w.kindsOf(q.Accept))
	}
	return fmt.Sprintf(w.ManyFiles, q.most, w.size(maxFile), w.kindsOf(q.Accept))
}

// told is the type of a file by its first bytes, whatever its name says.
func told(head []byte) (string, fileType, bool) {
	sniffed, _, _ := mime.ParseMediaType(http.DetectContentType(head))
	t, ok := fileTypes[sniffed]
	return sniffed, t, ok && !bytes.HasPrefix(head, []byte("#!"))
}

// toldByIndex opens an archive: a document and a sheet are one, and so are
// programs. ok is false for a program and for what does not open.
func toldByIndex(r io.ReaderAt, size int64) (t fileType, ok bool) {
	all, err := zip.NewReader(&upTo{r, maxZipIndex}, size)
	if err != nil {
		return t, false
	}
	has := func(name string) bool {
		return slices.ContainsFunc(all.File, func(f *zip.File) bool {
			return strings.EqualFold(path.Base(f.Name), name) || strings.EqualFold(f.Name, name)
		})
	}
	switch {
	case has("vbaProject.bin"), has("META-INF/MANIFEST.MF"), has("AndroidManifest.xml"):
		return t, false
	case has("word/document.xml"):
		return wordFile, true
	case has("xl/workbook.xml"):
		return excelFile, true
	}
	return fileTypes[zipped], true
}

// upTo ends the reading of an archive whose list of files has no end.
type upTo struct {
	io.ReaderAt
	left int
}

func (u *upTo) ReadAt(p []byte, off int64) (int, error) {
	if u.left -= len(p); u.left < 0 {
		return 0, errors.New("the list of files is too long")
	}
	return u.ReaderAt.ReadAt(p, off)
}

// nameOf is a file's name without its folders, with an end that says what it
// is: a program that calls itself a text does not start from a card.
func nameOf(sent string, t fileType) string {
	name := path.Base(strings.ReplaceAll(clean(sent), `\`, "/"))
	if name = strings.Trim(oneLine(name, math.MaxInt), ". "); name == "" || name == "/" {
		name = "file"
	}
	if len(t.ends) > 0 && !slices.Contains(t.ends, strings.ToLower(path.Ext(name))) {
		name += t.ends[0]
	}
	return name
}

var errNoRoom = errors.New("the files that wait are as many as an organization may have")

// keepFile keeps what r gives until its card has it, a piece at a time: this
// service has little memory and no disk. What a form does not take is read to
// its end, so that the visitor's browser listens to why.
func (s *service) keepFile(ctx context.Context, f form, q ask, name string, r io.Reader, w words) (sentFile, error) {
	name = nameOf(name, fileType{})
	refuse := func(size int64, why string) (sentFile, error) {
		n, err := io.Copy(io.Discard, r)
		if size+n > maxFile {
			why = fmt.Sprintf(w.FileLarge, name, w.size(size+n), w.size(maxFile))
		}
		return sentFile{Name: name, Size: size + n, wrong: why}, err
	}
	if n := utf8.RuneCountInString(name); n > maxFileName {
		return refuse(0, fmt.Sprintf(w.FileName, n, maxFileName, n-maxFileName))
	}
	notTaken := fmt.Sprintf(w.FileKind, oneLine(name, 60), w.kindsOf(q.Accept))
	piece := make([]byte, pieceSize)
	n, err := io.ReadFull(r, piece)
	switch {
	case errors.Is(err, io.EOF):
		return refuse(0, fmt.Sprintf(w.FileEmpty, name))
	case err != nil && !errors.Is(err, io.ErrUnexpectedEOF):
		return sentFile{}, err
	}
	sniffed, t, ok := told(piece[:n])
	takes := func(t fileType) bool {
		return slices.ContainsFunc(t.kinds, func(k string) bool { return slices.Contains(q.Accept, k) })
	}
	if !ok || sniffed != zipped && !takes(t) {
		return refuse(int64(n), notTaken)
	}
	id, err := s.db.addFile(ctx, f)
	if err != nil {
		return sentFile{}, err
	}
	kept := false
	defer func() {
		if !kept {
			s.forgetFiles(ctx, id)
		}
	}()
	size := int64(0)
	for at := 0; ; at++ {
		if size += int64(n); size > maxFile {
			return refuse(size, "")
		}
		if err := s.db.addPiece(ctx, f, id, at, piece[:n]); err != nil {
			_, _ = refuse(size, "")
			return sentFile{}, err
		}
		if n < pieceSize {
			break
		}
		if n, err = io.ReadFull(r, piece); errors.Is(err, io.EOF) {
			break
		} else if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			return sentFile{}, err
		}
	}
	if sniffed == zipped {
		if t, ok = toldByIndex(&pieces{ctx: ctx, db: s.db, id: id, at: -1}, size); !ok || !takes(t) {
			return refuse(size, notTaken)
		}
	}
	name = nameOf(name, t)
	if err := s.db.nameFile(ctx, id, name); err != nil {
		return sentFile{}, err
	}
	kept = true
	return sentFile{ID: id, Name: name, Size: size}, nil
}

func (s *service) forgetFiles(ctx context.Context, ids ...string) {
	if err := s.db.dropFiles(context.WithoutCancel(ctx), ids); err != nil {
		s.log.Error("the files of a refused answer were not erased now", "error", err)
	}
}

// readFiles is the answer to a question of files.
func (q ask) readFiles(w words) (shown, wrong string) {
	if n := len(q.sent); n > q.most {
		return "", fmt.Sprintf(w.FilesMany, n, q.most, n-q.most)
	}
	var lines, bad []string
	for _, f := range q.sent {
		if f.wrong != "" {
			bad = append(bad, f.wrong)
		}
		lines = append(lines, f.Name+" ("+w.size(f.Size)+" "+w.MB+")")
	}
	return strings.Join(lines, "\n"), strings.Join(bad, " ")
}

// giveFiles gives the files of one answer to its card, one at a time: each is
// held in memory. It says whether there was one.
func (s *service) giveFiles(ctx context.Context, all *officeext.Installations) (bool, error) {
	by, ids, err := installed(ctx, all)
	if err != nil {
		return false, err
	}
	g, err := s.db.dueFiles(ctx, ids)
	if err != nil || g.row == 0 {
		return false, err
	}
	in := by[g.installation]
	for _, f := range g.files {
		data, err := s.db.file(ctx, f.ID)
		if err == nil {
			err = in.Office.AttachFile(ctx, g.card, f.Name, data)
		}
		if codeOf(err) == "not_found" {
			// Somebody deleted the card, so there is nothing to join them to.
			return true, s.db.filesGiven(context.WithoutCancel(ctx), g.row)
		}
		if err != nil {
			wait := min(s.retry<<min(g.attempts-1, 20), longestWait)
			s.log.Warn("the files of an answer wait", "installation", g.installation, "attempts", g.attempts, "office", codeOf(err), "error", err)
			return true, s.db.filesLater(context.WithoutCancel(ctx), g.row, wait)
		}
		if err := s.db.dropFiles(context.WithoutCancel(ctx), []string{f.ID}); err != nil {
			return true, err
		}
	}
	if err := s.db.filesGiven(context.WithoutCancel(ctx), g.row); err != nil {
		return true, err
	}
	_ = in.Office.PageChanged(ctx, officeext.PageChange{Page: page, TeamID: g.team})
	return true, nil
}

// workOnFiles is apart from the cards, which must not wait for a large file.
func (s *service) workOnFiles(ctx context.Context, all *officeext.Installations) {
	tick := time.NewTicker(s.every)
	defer tick.Stop()
	for {
		some, err := s.giveFiles(ctx, all)
		if err != nil && ctx.Err() == nil {
			s.log.Error("the files were not read", "error", err)
		}
		if some && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
