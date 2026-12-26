package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	officeext "github.com/cto-up/office-ext-go"
)

// The kinds of a question. Those of a board's fields are answered as text,
// number, date, choice, choices or tick.
const (
	askShort   = "short"
	askLong    = "long"
	askEmail   = "email"
	askPhone   = "phone"
	askNumber  = "number"
	askLink    = "link"
	askDate    = "date"
	askTime    = "time"
	askChoice  = "choice"
	askChoices = "choices"
	askList    = "list"
	askScale   = "scale"
	askRanking = "ranking"
	askGrid    = "grid"
	askFile    = "file"
	// askTitle starts a part of the form: nobody answers it.
	askTitle = "title"
	// askField is a field of the board, and askTick how a box to tick is answered.
	askField = "field"
	askTick  = "tick"
)

var kinds = []string{
	askShort, askLong, askEmail, askPhone, askNumber, askLink, askDate, askTime, askChoice, askChoices, askList,
	askScale, askRanking, askGrid, askFile, askTitle, askField,
}

// What a question holds at most, in characters where it is a text.
const (
	maxQuestionID = 20
	maxLabel      = 200
	maxHelp       = 500
	maxChoices    = 50
	maxChoice     = 200
	maxRows       = 20
	maxColumns    = 10
	maxEnd        = 40
	maxBound      = 1e15
	maxScale      = 10
)

// question is one of a form, as its author left it: it may be half written.
type question struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Label    string `json:"label"`
	Help     string `json:"help,omitempty"`
	Required bool   `json:"required,omitempty"`
	// Reply says that the address given here is the one to answer.
	Reply   bool     `json:"reply,omitempty"`
	Choices []choice `json:"choices,omitempty"`
	Rows    []choice `json:"rows,omitempty"`
	// Min and Max bound a number and a scale; Max is also how many choices or
	// files may be picked.
	Min  *float64 `json:"min,omitempty"`
	Max  *float64 `json:"max,omitempty"`
	Low  string   `json:"low,omitempty"`
	High string   `json:"high,omitempty"`
	// Accept are the kinds of files it takes.
	Accept []string `json:"accept,omitempty"`
	// Show is empty for a question that is always asked.
	Show *condition `json:"show,omitempty"`
	// Field is the key of the board's field. FieldLabel is its name at the last
	// save, for a field that left the board since.
	Field      string `json:"field,omitempty"`
	FieldLabel string `json:"fieldLabel,omitempty"`
}

var keyRe = regexp.MustCompile(fmt.Sprintf(`^[a-z0-9]{1,%d}$`, maxQuestionID))

func (q question) name() string {
	for _, s := range []string{q.Label, q.FieldLabel} {
		if s = oneLine(s, 60); s != "" {
			return s
		}
	}
	return "…"
}

// check refuses what no page sends, and says what an author can correct.
func (q *question) check(i int) error {
	if !keyRe.MatchString(q.ID) || q.ID == inputEmail || !slices.Contains(kinds, q.Kind) {
		return errNotOurs
	}
	q.Label, q.Help, q.Low, q.High = flat(q.Label), visible(q.Help), flat(q.Low), flat(q.High)
	en, fr := fmt.Sprintf("Question %d (“%s”): ", i+1, q.name()), fmt.Sprintf("Question %d (« %s ») : ", i+1, q.name())
	for _, t := range []struct {
		en, fr, text string
		limit        int
	}{
		{"the question", "la question", q.Label, maxLabel},
		{"the help text", "l'aide", q.Help, maxHelp},
		{"the word of the lowest value", "le mot de la valeur la plus basse", q.Low, maxEnd},
		{"the word of the highest value", "le mot de la valeur la plus haute", q.High, maxEnd},
	} {
		if n := utf8.RuneCountInString(t.text); n > t.limit {
			return tooLong("questions", en+t.en, fr+t.fr, n, t.limit)
		}
	}
	columns := maxChoices
	if q.Kind == askGrid {
		columns = maxColumns
	}
	for _, l := range []struct {
		en, fr string
		list   []choice
		limit  int
	}{{"choices", "choix", q.Choices, columns}, {"lines", "lignes", q.Rows, maxRows}} {
		if n := len(l.list); n > l.limit {
			return problem("questions",
				fmt.Sprintf("%s%d %s; the limit is %d. Remove %d.", en, n, l.en, l.limit, n-l.limit),
				fmt.Sprintf("%s%d %s ; la limite est %d. Retirez-en %d.", fr, n, l.fr, l.limit, n-l.limit))
		}
		for j := range l.list {
			c := &l.list[j]
			c.Label = flat(c.Label)
			if !keyRe.MatchString(c.Key) || slices.ContainsFunc(l.list[:j], func(o choice) bool { return o.Key == c.Key }) {
				return errNotOurs
			}
			if n := utf8.RuneCountInString(c.Label); n > maxChoice {
				return tooLong("questions", en+"a choice", fr+"un choix", n, maxChoice)
			}
		}
	}
	for j, kind := range q.Accept {
		if !slices.Contains(fileKinds, kind) || slices.Contains(q.Accept[:j], kind) {
			return errNotOurs
		}
	}
	return q.checkBounds(en, fr)
}

func (q *question) checkBounds(en, fr string) error {
	for _, b := range []*float64{q.Min, q.Max} {
		if b != nil && (*b < -maxBound || *b > maxBound) {
			return problem("questions",
				fmt.Sprintf("%sa limit is from -%.0f to %.0f. Give a smaller one.", en, maxBound, maxBound),
				fmt.Sprintf("%sune limite va de -%.0f à %.0f. Donnez-en une plus petite.", fr, maxBound, maxBound))
		}
	}
	switch low, high := q.scale(); {
	case q.Kind == askNumber && q.Min != nil && q.Max != nil && *q.Min > *q.Max:
		return problem("questions", en+"the lowest number is over the highest. Swap them.", fr+"le plus petit nombre dépasse le plus grand. Échangez-les.")
	case q.Kind == askScale && (low < 0 || low > 1 || high < 2 || high > maxScale):
		return problem("questions",
			fmt.Sprintf("%sa scale starts at 0 or 1 and ends at 2 to %d. Pick other ends.", en, maxScale),
			fmt.Sprintf("%sune échelle commence à 0 ou 1 et finit de 2 à %d. Choisissez d'autres bornes.", fr, maxScale))
	case q.Kind == askChoices && q.Max != nil && (*q.Max < 1 || *q.Max > maxChoices):
		return problem("questions",
			fmt.Sprintf("%speople pick from 1 to %d choices. Give another number.", en, maxChoices),
			fmt.Sprintf("%son choisit de 1 à %d réponses. Donnez un autre nombre.", fr, maxChoices))
	case q.Kind == askFile && q.Max != nil && *q.Max < 1:
		return problem("questions",
			fmt.Sprintf("%speople give from 1 to %d files. Give another number.", en, maxFiles),
			fmt.Sprintf("%son donne de 1 à %d fichiers. Donnez un autre nombre.", fr, maxFiles))
	}
	return nil
}

// scale is 1 to 5 until the author says otherwise.
func (q question) scale() (low, high int) {
	low, high = 1, 5
	if q.Min != nil {
		low = int(*q.Min)
	}
	if q.Max != nil {
		high = int(*q.Max)
	}
	return low, high
}

// files is how many it takes, one until the author says otherwise.
func (q question) files() int {
	switch {
	case q.Kind != askFile:
		return 0
	case q.Max == nil:
		return 1
	}
	return int(*q.Max)
}

// written leaves out the choices that have no words yet.
func written(all []choice) []choice {
	out := []choice{}
	for _, c := range all {
		if c.Label = strings.TrimSpace(c.Label); c.Label != "" {
			out = append(out, c)
		}
	}
	return out
}

// ask is a question as a visitor meets it.
type ask struct {
	question
	// as is how it is answered, and on the board's field, if it is one.
	as string
	on field
	// input is the name of its input, or the start of theirs.
	input string
	// most is a text's length, or how many choices or files may be picked.
	most int
	// sent are the files somebody gave.
	sent []sentFile
	// ours says that the words are the page's, not the author's.
	ours bool
}

var fieldAs = map[string]string{kindText: askLong, kindNumber: askNumber, kindDate: askDate, kindChoice: askChoice, kindMultiChoice: askChoices, kindCheckbox: askTick}

// asks are the questions that are ready, with the board as it is now. One of
// them asks for the address to answer: the author's, or ours at the end.
// An anonymous form asks for none.
func (f form) asks(fields []field, w words) []ask {
	var out []ask
	reply := false
	for _, q := range f.Questions {
		a := ask{question: q, as: q.Kind, input: inputField + q.ID, most: maxShort}
		a.Label, a.Help = strings.TrimSpace(q.Label), strings.TrimSpace(q.Help)
		if q.Kind == askField {
			on, ok := fieldByKey(fields, q.Field)
			if !ok {
				continue
			}
			a.on, a.as, a.Choices, a.most = on, fieldAs[on.Kind], on.Choices, maxText
			if a.Label == "" {
				a.Label = on.Label
			}
		}
		a.Choices, a.Rows = written(a.Choices), written(q.Rows)
		switch a.as {
		case askLong:
			if a.on.Key == "" {
				a.most = maxLong
			}
		case askLink:
			a.most = maxLink
		case askEmail:
			a.most = maxAddress
			a.Reply = q.Reply && !reply
			a.Required, reply = a.Required || a.Reply, reply || a.Reply
		case askFile:
			a.most = q.files()
			if len(a.Accept) == 0 {
				a.Accept = usualFiles
			}
		case askChoices:
			a.most = min(len(a.Choices), maxPicked)
			if a.on.Key == "" {
				a.most = len(a.Choices)
				if q.Max != nil {
					a.most = min(a.most, int(*q.Max))
				}
			}
		}
		needs := slices.Contains([]string{askChoice, askChoices, askList, askRanking, askGrid}, a.as)
		if a.Label == "" || needs && len(a.Choices) == 0 || a.as == askGrid && len(a.Rows) == 0 {
			continue
		}
		if a.Reply {
			a.Show = nil
		}
		out = append(out, a)
	}
	if !reply && !f.Anonymous {
		out = append(out, ask{question: question{ID: inputEmail, Label: w.Email, Help: w.EmailHint, Required: true, Reply: true}, as: askEmail, input: inputEmail, most: maxAddress, ours: true})
	}
	return out
}

var errNotOurs = officeext.Problem{Message: officeext.Text{
	"en": "This is not what the page Forms sends. Nothing was saved. Open the form again.",
	"fr": "Ce n'est pas ce que la page Formulaires envoie. Rien n'a été enregistré. Rouvrez le formulaire.",
}}
