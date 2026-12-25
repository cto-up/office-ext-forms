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
	"unicode/utf8"
)

// What an answer holds at most. A text and a list are what a field of Office takes.
const (
	maxText    = 500
	maxPicked  = 20
	maxAddress = 254
	// maxTypedNumber is in characters, as typed.
	maxTypedNumber = 30
	// maxAnswer is all the values of a card, in bytes of JSON.
	maxAnswer = 15_000
)

const (
	inputEmail = "email"
	// inputTrap is a field nobody sees: only a robot fills it.
	inputTrap  = "website"
	inputToken = "token"
	inputField = "q-"
)

// value is what somebody answered to one question.
type value struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
	// Value is what the card's field takes, and Shown what a person reads.
	Value any    `json:"value"`
	Shown string `json:"shown"`
}

type answer struct {
	Email  string  `json:"email"`
	Values []value `json:"values"`
}

// readAnswer checks what a visitor sent. wrong has a sentence for each question
// to correct, by the name of its input; all is one about the whole answer.
func readAnswer(typed url.Values, fields []field, required []bool, w words) (a answer, wrong map[string]string, all string) {
	wrong = map[string]string{}
	for i, f := range fields {
		name := inputField + f.Key
		v, shown, why := readValue(f, typed[name], w)
		if why == "" && v == nil && required[i] {
			why = w.missing(f.Kind)
		}
		if why != "" {
			wrong[name] = why
		} else if v != nil {
			a.Values = append(a.Values, value{f.Key, f.Label, f.Kind, v, shown})
		}
	}
	a.Email = strings.TrimSpace(typed.Get(inputEmail))
	switch n := utf8.RuneCountInString(a.Email); {
	case n == 0:
		wrong[inputEmail] = w.EmailMissing
	case n > maxAddress:
		wrong[inputEmail] = fmt.Sprintf(w.TooLong, n, maxAddress, n-maxAddress)
	case !isEmail(a.Email):
		wrong[inputEmail] = w.EmailWrong
	}
	if raw, _ := json.Marshal(a.fields()); len(wrong) == 0 && len(raw) > maxAnswer {
		all = fmt.Sprintf(w.AnswerTooLarge, (len(raw)+999)/1000, maxAnswer/1000)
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

func readValue(f field, typed []string, w words) (v any, shown, wrong string) {
	one := ""
	if len(typed) > 0 {
		one = clean(typed[0])
	}
	if one == "" && f.Kind != kindMultiChoice {
		return nil, "", ""
	}
	switch f.Kind {
	case kindText:
		if n := utf8.RuneCountInString(one); n > maxText {
			return nil, "", fmt.Sprintf(w.TooLong, n, maxText, n-maxText)
		}
		return one, one, ""
	case kindNumber:
		if n := utf8.RuneCountInString(one); n > maxTypedNumber {
			return nil, "", fmt.Sprintf(w.TooLong, n, maxTypedNumber, n-maxTypedNumber)
		}
		n, err := strconv.ParseFloat(strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "", ",", ".").Replace(one), 64)
		if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
			return nil, "", w.NumberWrong
		}
		return n, one, ""
	case kindDate:
		day, err := time.Parse(time.DateOnly, one)
		if err != nil || day.Year() < 1000 {
			return nil, "", w.DateWrong
		}
		return one, one, ""
	case kindCheckbox:
		return true, w.Yes, ""
	case kindChoice:
		i := slices.IndexFunc(f.Choices, func(c choice) bool { return c.Key == one })
		if i < 0 {
			return nil, "", w.ChoiceGone
		}
		return one, f.Choices[i].Label, ""
	}
	if len(typed) > maxPicked {
		return nil, "", fmt.Sprintf(w.TooMany, len(typed), maxPicked, len(typed)-maxPicked)
	}
	var keys, labels []string
	for _, key := range typed {
		i := slices.IndexFunc(f.Choices, func(c choice) bool { return c.Key == key })
		if i < 0 {
			return nil, "", w.ChoiceGone
		}
		if !slices.Contains(keys, key) {
			keys, labels = append(keys, key), append(labels, f.Choices[i].Label)
		}
	}
	if len(keys) == 0 {
		return nil, "", ""
	}
	return keys, strings.Join(labels, ", "), ""
}

// fields are the values as a card takes them.
func (a answer) fields() map[string]any {
	out := map[string]any{fieldFrom: a.Email}
	for _, v := range a.Values {
		out[v.Key] = v.Value
	}
	return out
}
