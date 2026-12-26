package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	officeext "github.com/cto-up/office-ext-go"
)

const (
	// maxExport is the text of one file, in bytes: Office takes a file of 25 MB.
	// The answers over it are in a next file.
	maxExport     = 20 << 20
	maxExportName = 100
)

type cell struct {
	text   string
	number *float64
	date   *time.Time
}

var exportWords = map[string]struct{ sent, email, card, name, who string }{
	"en": {"Sent (UTC)", "Email", "Card", "Answers", "Name"},
	"fr": {"Envoyé (UTC)", "Email", "Carte", "Réponses", "Nom"},
}

// table has one line an answer, and one column a question. That of an anonymous
// form has nothing else.
func table(in officeext.Installation, f form, asks []ask, all []said, lang string) [][]cell {
	w := exportWords[lang]
	var columns []choice
	for _, q := range asks {
		if q.as != askTitle && !q.Reply {
			columns = append(columns, choice{q.ID, q.Label})
		}
	}
	for _, x := range all {
		for _, v := range x.answer.Values {
			columns = addChoice(columns, choice{v.ID, v.Label})
		}
	}
	head := []cell{{text: w.sent}, {text: w.email}}
	named := slices.ContainsFunc(all, func(x said) bool { return x.answer.Name != "" })
	if named {
		head = append(head, cell{text: w.who})
	}
	if f.Anonymous {
		head = nil
	}
	first := len(head)
	for _, c := range columns {
		head = append(head, cell{text: c.Label})
	}
	if !f.Anonymous {
		head = append(head, cell{text: w.card})
	}
	out := [][]cell{head}
	for _, x := range all {
		at := x.at.UTC()
		row := make([]cell, len(head))
		if !f.Anonymous {
			row[0], row[1] = cell{date: &at}, cell{text: x.answer.Email}
		}
		if named {
			row[2] = cell{text: x.answer.Name}
		}
		for _, v := range x.answer.Values {
			one := cell{text: v.Shown, number: v.Number}
			if v.Picks != nil {
				one.text = strings.ReplaceAll(v.Shown, "\n", "; ")
			}
			row[first+slices.IndexFunc(columns, func(c choice) bool { return c.Key == v.ID })] = one
		}
		if x.card != "" {
			row[len(row)-1] = cell{text: cardURL(in, x.card)}
		}
		out = append(out, row)
	}
	return out
}

// formulaRe finds where a spreadsheet would start to compute: the start of a
// cell, or what follows a separator, for a program that splits on another one.
var formulaRe = regexp.MustCompile(`(^|[,;\t\r\n])([=+\-@＝＋－＠])`)

func harmless(s string) string { return formulaRe.ReplaceAllString(s, "$1'$2") }

// asCSV is for Excel too: its mark says UTF-8, and Excel in French splits on ";".
func asCSV(rows [][]cell, lang string) ([]byte, error) {
	var out bytes.Buffer
	out.WriteString("\ufeff")
	w := csv.NewWriter(&out)
	w.UseCRLF = true
	if lang == french.Lang {
		w.Comma = ';'
	}
	for _, row := range rows {
		line := make([]string, len(row))
		for i, c := range row {
			switch {
			case c.date != nil:
				line[i] = c.date.Format("2006-01-02 15:04")
			case c.number != nil:
				line[i] = strconv.FormatFloat(*c.number, 'f', -1, 64)
				if lang == french.Lang {
					line[i] = strings.Replace(line[i], ".", ",", 1)
				}
			default:
				line[i] = harmless(c.text)
			}
		}
		if err := w.Write(line); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return out.Bytes(), w.Error()
}

const (
	xmlHead  = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	sheetsNS = `http://schemas.openxmlformats.org/spreadsheetml/2006/main`
	relsNS   = `http://schemas.openxmlformats.org/officeDocument/2006/relationships`
	packNS   = `http://schemas.openxmlformats.org/package/2006/`
	docType  = `application/vnd.openxmlformats-officedocument.spreadsheetml.`
	// The styles of a cell: 1 is bold, and 2 a date with its time.
	xlsxStyles = `<styleSheet xmlns="` + sheetsNS + `"><fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
		`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border/></borders>` +
		`<cellStyleXfs count="1"><xf/></cellStyleXfs><cellXfs count="3"><xf xfId="0"/><xf xfId="0" fontId="1" applyFont="1"/><xf xfId="0" numFmtId="22" applyNumberFormat="1"/></cellXfs></styleSheet>`
)

var xlsxParts = [][2]string{
	{"[Content_Types].xml", `<Types xmlns="` + packNS + `content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Override PartName="/xl/workbook.xml" ContentType="` + docType + `sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="` + docType + `worksheet+xml"/>` +
		`<Override PartName="/xl/styles.xml" ContentType="` + docType + `styles+xml"/></Types>`},
	{"_rels/.rels", `<Relationships xmlns="` + packNS + `relationships"><Relationship Id="rId1" Type="` + relsNS + `/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
	{"xl/workbook.xml", `<workbook xmlns="` + sheetsNS + `" xmlns:r="` + relsNS + `"><sheets><sheet name="Forms" sheetId="1" r:id="rId1"/></sheets></workbook>`},
	{"xl/_rels/workbook.xml.rels", `<Relationships xmlns="` + packNS + `relationships"><Relationship Id="rId1" Type="` + relsNS + `/worksheet" Target="worksheets/sheet1.xml"/>` +
		`<Relationship Id="rId2" Type="` + relsNS + `/styles" Target="styles.xml"/></Relationships>`},
	{"xl/styles.xml", xlsxStyles},
}

// asXLSX writes every text as a text: Excel computes none of them.
func asXLSX(rows [][]cell) ([]byte, error) {
	var out, sheet bytes.Buffer
	sheet.WriteString(`<worksheet xmlns="` + sheetsNS + `"><sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>` +
		`<cols><col min="1" max="1" width="18" customWidth="1"/><col min="2" max="` + strconv.Itoa(len(rows[0])) + `" width="28" customWidth="1"/></cols><sheetData>`)
	for i, row := range rows {
		sheet.WriteString("<row>")
		for _, c := range row {
			switch {
			case c.date != nil:
				fmt.Fprintf(&sheet, `<c s="2"><v>%.6f</v></c>`, float64(c.date.Unix())/86400+25569)
			case c.number != nil:
				fmt.Fprintf(&sheet, `<c><v>%s</v></c>`, strconv.FormatFloat(*c.number, 'f', -1, 64))
			case c.text == "":
				sheet.WriteString("<c/>")
			default:
				style := ""
				if i == 0 {
					style = ` s="1"`
				}
				sheet.WriteString(`<c` + style + ` t="inlineStr"><is><t xml:space="preserve">`)
				_ = xml.EscapeText(&sheet, []byte(c.text)) // a buffer takes all
				sheet.WriteString(`</t></is></c>`)
			}
		}
		sheet.WriteString("</row>")
	}
	sheet.WriteString(`</sheetData></worksheet>`)
	z := zip.NewWriter(&out)
	for _, part := range append(slices.Clone(xlsxParts), [2]string{"xl/worksheets/sheet1.xml", sheet.String()}) {
		w, err := z.Create(part[0])
		if err == nil {
			_, err = io.WriteString(w, xmlHead+part[1])
		}
		if err != nil {
			return nil, err
		}
	}
	err := z.Close()
	return out.Bytes(), err
}

var notInNameRe = regexp.MustCompile(`[\\/:*?"<>|]+`)

// export leaves a file for the person. When all does not fit in one, it says
// where the next one starts.
func (s *service) export(ctx context.Context, in officeext.Installation, run officeext.Run) (string, error) {
	a, before, err := readAsked(run)
	if err != nil {
		return "", err
	}
	if run.TeamID == "" || a.Format != "csv" && a.Format != "xlsx" {
		return "", errNotOurs
	}
	f, err := s.readable(ctx, in, run, a.ID)
	if err != nil {
		return "", err
	}
	var all []said
	weight, next := 0, ""
	w, _, err := s.db.which(ctx, f, which{installation: in.ID, team: f.team, form: f.ID, before: before, most: maxSummed + 1})
	if err != nil {
		return "", err
	}
	if w.none {
		return "", tooFew(f)
	}
	if err := s.db.said(ctx, w, func(x said) bool {
		for _, v := range x.answer.Values {
			weight += len(v.Shown)
		}
		if len(all) == maxSummed || weight > maxExport {
			next = strconv.FormatInt(all[len(all)-1].id, 10)
			return false
		}
		all = append(all, x)
		return true
	}); err != nil {
		return "", err
	}
	if len(all) == 0 {
		return "", problem("", "This form keeps no answers at the moment: there is nothing to export.", "Ce formulaire ne garde pas de réponses pour l'instant : il n'y a rien à exporter.")
	}
	lang := wordsIn(run.Locale).Lang
	p, _ := s.placeOf(ctx, f.installation, f.team)
	rows := table(in, f, f.asks(p.fields, wordsIn(f.lang)), all, lang)
	write := asXLSX
	if a.Format == "csv" {
		write = func(rows [][]cell) ([]byte, error) { return asCSV(rows, lang) }
	}
	data, err := write(rows)
	if err != nil {
		return "", err
	}
	name := oneLine(notInNameRe.ReplaceAllString(exportWords[lang].name+" "+f.titled(), " "), maxExportName)
	file, err := run.GiveFile(ctx, name+"."+a.Format, data)
	if err != nil {
		return "", err
	}
	return saidDone.In(run.Locale), run.SetData(map[string]any{"file": file, "answers": len(all), "next": next})
}
