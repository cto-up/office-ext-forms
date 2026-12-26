package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// What an answer holds at most, in characters. maxText and maxPicked are what a
// field of Office takes.
const (
	maxShort   = 200
	maxLong    = 4000
	maxText    = 500
	maxPicked  = 20
	maxAddress = 254
	maxPhone   = 30
	maxLink    = 1000
	// maxTypedNumber is as typed.
	maxTypedNumber = 30
	// maxAnswer is all the values of a card's fields, in bytes of JSON.
	maxAnswer = 15_000
	// maxQuoted is all the answers as the text of a card has them: Office takes
	// 20,000 characters, with the questions.
	maxQuoted = 12_000
)

const (
	inputEmail = "email"
	// inputTrap is a field nobody sees: only a robot fills it.
	inputTrap  = "website"
	inputToken = "token"
	inputField = "q-"
	// inputLater keeps the answers for later, under the link of inputDraft if any.
	inputLater = "later"
	inputDraft = "draft"
	// inputSeen is what the page said about who sees the answers, seenAnonymous
	// or nothing.
	inputSeen     = "seen"
	seenAnonymous = "anonymous"
)

// value is what somebody answered to one question.
type value struct {
	// ID and As are the question's; an answer of the version before has neither.
	ID string `json:"id,omitempty"`
	As string `json:"as,omitempty"`
	// Key is the board's field, and empty for a question of the form's own.
	Key   string `json:"key,omitempty"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
	// Value is what the card's field takes, and Shown what a person reads.
	Value any    `json:"value,omitempty"`
	Shown string `json:"shown"`
	// Picks are the choices, in their order for a ranking, and Number a number
	// or a place on a scale: what the summary counts.
	Picks  []pick   `json:"picks,omitempty"`
	Number *float64 `json:"number,omitempty"`
}

// pick is one choice of an answer, on a line for a grid. It has its words as
// they were: the author may change them.
type pick struct {
	choice
	Line *choice `json:"line,omitempty"`
}

type answer struct {
	Email string `json:"email"`
	// Person is who answered inside Office, by the id Office gives, and Name
	// theirs. Both are empty for a stranger.
	Person string  `json:"person,omitempty"`
	Name   string  `json:"name,omitempty"`
	Values []value `json:"values"`
	// files are those to join to the card.
	files []string
}

// readAnswer checks what a visitor sent. wrong has a sentence for each question
// to correct, by the name of its input; all is one about the whole answer.
func readAnswer(typed url.Values, asks []ask, w words) (a answer, wrong map[string]string, all string) {
	wrong = map[string]string{}
	quoted := 0
	given := map[string][]string{}
	for _, q := range asks {
		if !q.Show.holds(given) {
			continue
		}
		given[q.ID] = q.given(typed)
		if q.as == askTitle {
			continue
		}
		v, shown, why := q.read(typed, w)
		if why == "" && shown == "" && q.Required {
			why = w.missing(q)
		}
		switch {
		case why != "":
			wrong[q.input] = why
		case shown == "":
		case q.Reply:
			a.Email = shown
		default:
			one := value{ID: q.ID, As: q.as, Label: q.Label, Kind: q.as, Shown: shown}
			one.Picks, one.Number = q.counted(typed, v)
			if q.on.Key != "" {
				one.Key, one.Kind, one.Value = q.on.Key, q.on.Kind, v
			}
			a.Values = append(a.Values, one)
			for _, f := range q.sent {
				a.files = append(a.files, f.ID)
			}
			quoted += utf8.RuneCountInString(quote(shown))
		}
	}
	if len(wrong) > 0 {
		return a, wrong, ""
	}
	if raw, _ := json.Marshal(a.fields()); len(raw) > maxAnswer {
		all = fmt.Sprintf(w.AnswerTooLarge, (len(raw)+999)/1000, maxAnswer/1000)
	} else if quoted > maxQuoted {
		all = fmt.Sprintf(w.AnswerTooLong, quoted, maxQuoted, quoted-maxQuoted)
	}
	return a, wrong, all
}

func isEmail(s string) bool {
	at, err := mail.ParseAddress(s)
	if err != nil || at.Address != s || clean(s) != s || strings.ContainsAny(s, " \t\n<>\"") {
		return false
	}
	domain := s[strings.LastIndex(s, "@")+1:]
	return strings.Contains(domain, ".") && !strings.HasPrefix(domain, "[")
}

func isPhone(s string) bool {
	digits := 0
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case !strings.ContainsRune("+-.()/ \u00a0\u202f", r):
			return false
		}
	}
	return digits >= 3 && digits <= 20
}

// webLink is the address somebody typed, with https:// when they left it out.
func webLink(s string) (string, bool) {
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	ok := err == nil && slices.Contains([]string{"http", "https"}, u.Scheme) && u.User == nil &&
		strings.Contains(strings.Trim(u.Hostname(), "."), ".") && !strings.ContainsFunc(s, unicode.IsSpace)
	return s, ok
}

func readNumber(typed string) (float64, bool) {
	n, err := strconv.ParseFloat(strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "", ",", ".").Replace(typed), 64)
	return n, err == nil && !math.IsInf(n, 0) && !math.IsNaN(n)
}

func labelOf(all []choice, key string) (string, bool) {
	i := slices.IndexFunc(all, func(c choice) bool { return c.Key == key })
	if i < 0 {
		return "", false
	}
	return all[i].Label, true
}

// longest is what somebody may type, in characters.
func (q ask) longest() int {
	switch q.as {
	case askChoices:
		return maxShort
	case askNumber:
		return maxTypedNumber
	case askPhone:
		return maxPhone
	}
	return q.most
}

// read is the answer to q: what a field takes, what a person reads, and what is
// wrong with it. All three are empty when it is left empty.
func (q ask) read(typed url.Values, w words) (v any, shown, wrong string) {
	switch q.as {
	case askChoices:
		return q.readChoices(typed[q.input], w)
	case askRanking:
		return q.readRanking(typed, w)
	case askGrid:
		return q.readGrid(typed, w)
	case askFile:
		shown, wrong = q.readFiles(w)
		return nil, shown, wrong
	}
	one := clean(typed.Get(q.input))
	if one == "" {
		return nil, "", ""
	}
	most := q.longest()
	if n := utf8.RuneCountInString(one); n > most {
		return nil, "", fmt.Sprintf(w.TooLong, n, most, n-most)
	}
	switch q.as {
	case askEmail:
		if !isEmail(one) {
			return nil, "", w.EmailWrong
		}
	case askPhone:
		if !isPhone(one) {
			return nil, "", w.PhoneWrong
		}
	case askLink:
		link, ok := webLink(one)
		if !ok {
			return nil, "", w.LinkWrong
		}
		one = link
	case askNumber:
		n, ok := readNumber(one)
		if !ok {
			return nil, "", w.NumberWrong
		}
		if q.Min != nil && n < *q.Min || q.Max != nil && n > *q.Max {
			return nil, "", w.between(q.Min, q.Max)
		}
		return n, one, ""
	case askDate:
		if day, err := time.Parse(time.DateOnly, one); err != nil || day.Year() < 1000 {
			return nil, "", w.DateWrong
		}
	case askTime:
		if _, err := time.Parse("15:04", one); err != nil {
			return nil, "", w.TimeWrong
		}
	case askTick:
		return true, w.Yes, ""
	case askChoice, askList:
		label, ok := labelOf(q.Choices, one)
		if !ok {
			return nil, "", w.ChoiceGone
		}
		return one, label, ""
	case askScale:
		low, high := q.scale()
		n, err := strconv.Atoi(one)
		if err != nil || n < low || n > high {
			return nil, "", w.ChoiceGone
		}
		return n, fmt.Sprintf("%d / %d", n, high), ""
	case askShort:
		one = flat(one)
	}
	return one, one, ""
}

func (q ask) readChoices(typed []string, w words) (v any, shown, wrong string) {
	var keys, labels []string
	for _, key := range typed {
		label, ok := labelOf(q.Choices, key)
		if !ok {
			return nil, "", w.ChoiceGone
		}
		if !slices.Contains(keys, key) {
			keys, labels = append(keys, key), append(labels, label)
		}
	}
	if n := len(keys); n > q.most {
		return nil, "", fmt.Sprintf(w.TooMany, n, q.most, n-q.most)
	}
	if q.on.Key != "" {
		return keys, strings.Join(labels, ", "), ""
	}
	return keys, strings.Join(labels, "\n"), ""
}

// readRanking takes a place for each choice, 1 the first, and none twice.
func (q ask) readRanking(typed url.Values, w words) (v any, shown, wrong string) {
	places, given := make([]string, len(q.Choices)), 0
	for _, c := range q.Choices {
		at := typed.Get(q.input + "-" + c.Key)
		if at == "" {
			continue
		}
		given++
		n, err := strconv.Atoi(at)
		if err != nil || n < 1 || n > len(places) || places[n-1] != "" {
			return nil, "", w.RankingWrong
		}
		places[n-1] = fmt.Sprintf("%d. %s", n, c.Label)
	}
	if given == 0 {
		return nil, "", ""
	}
	if given < len(places) {
		return nil, "", w.RankingWrong
	}
	return nil, strings.Join(places, "\n"), ""
}

func (q ask) readGrid(typed url.Values, w words) (v any, shown, wrong string) {
	var lines []string
	for _, r := range q.Rows {
		key := typed.Get(q.input + "-" + r.Key)
		if key == "" {
			continue
		}
		label, ok := labelOf(q.Choices, key)
		if !ok {
			return nil, "", w.ChoiceGone
		}
		lines = append(lines, r.Label+": "+label)
	}
	if q.Required && len(lines) < len(q.Rows) {
		return nil, "", w.MissingLine
	}
	return nil, strings.Join(lines, "\n"), ""
}

// fields are the values as a card takes them.
func (a answer) fields() map[string]any {
	out := map[string]any{fieldFrom: a.Email}
	for _, v := range a.Values {
		if v.Key != "" {
			out[v.Key] = v.Value
		}
	}
	return out
}

// counted is what a summary needs of an answer that read took.
func (q ask) counted(typed url.Values, v any) (picks []pick, number *float64) {
	add := func(key string, line *choice) {
		if label, ok := labelOf(q.Choices, key); ok {
			picks = append(picks, pick{choice{key, label}, line})
		}
	}
	switch q.as {
	case askNumber:
		if n, ok := v.(float64); ok {
			number = &n
		}
	case askScale:
		if n, ok := v.(int); ok {
			at := float64(n)
			number = &at
		}
	case askChoice, askList:
		add(clean(typed.Get(q.input)), nil)
	case askChoices:
		keys, _ := v.([]string)
		for _, key := range keys {
			add(key, nil)
		}
	case askRanking:
		at := func(c choice) int {
			n, _ := strconv.Atoi(typed.Get(q.input + "-" + c.Key))
			return n
		}
		for _, c := range slices.SortedFunc(slices.Values(q.Choices), func(a, b choice) int { return at(a) - at(b) }) {
			add(c.Key, nil)
		}
	case askGrid:
		for _, r := range q.Rows {
			add(typed.Get(q.input+"-"+r.Key), &r)
		}
	}
	return picks, number
}

// quote is somebody's answer in the text of a card.
func quote(s string) string { return "> " + strings.ReplaceAll(s, "\n", "\n> ") }
