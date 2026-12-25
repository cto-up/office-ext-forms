package main

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

// How a condition compares an answer.
const (
	ruleIs       = "is"
	ruleIsNot    = "is_not"
	ruleContains = "contains"
	ruleEmpty    = "empty"
)

const (
	// maxRules is for one question.
	maxRules = 10
	// maxRuleValue is in characters.
	maxRuleValue = 200
)

// condition says when a question is asked. It reads the questions before it
// only, so that no two of them wait for each other.
type condition struct {
	// Any has one rule be enough, where all of them are needed.
	Any   bool   `json:"any,omitempty"`
	Rules []rule `json:"rules"`
}

type rule struct {
	Question string `json:"question"`
	Op       string `json:"op"`
	// Value is the key of a choice, or a text.
	Value string `json:"value,omitempty"`
}

// holds reads the answers given so far, by question. One that is not asked has
// none.
func (c *condition) holds(given map[string][]string) bool {
	if c == nil {
		return true
	}
	hit := func(r rule) bool { return r.holds(given[r.Question]) }
	if c.Any {
		return slices.ContainsFunc(c.Rules, hit)
	}
	return !slices.ContainsFunc(c.Rules, func(r rule) bool { return !hit(r) })
}

func (r rule) holds(given []string) bool {
	want := plain(r.Value)
	is := func(s string) bool { return plain(s) == want }
	switch r.Op {
	case ruleIs:
		return slices.ContainsFunc(given, is)
	case ruleIsNot:
		return !slices.ContainsFunc(given, is)
	case ruleContains:
		return slices.ContainsFunc(given, func(s string) bool { return strings.Contains(plain(s), want) })
	}
	return len(given) == 0
}

func plain(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// given is what was answered to q as it was typed, for the conditions.
func (q ask) given(typed url.Values) (out []string) {
	from := []string{q.input}
	switch q.as {
	case askFile:
		for _, f := range q.sent {
			out = append(out, f.Name)
		}
		return out
	case askRanking:
		from = nil
		for _, c := range q.Choices {
			from = append(from, q.input+"-"+c.Key)
		}
	case askGrid:
		from = nil
		for _, r := range q.Rows {
			from = append(from, q.input+"-"+r.Key)
		}
	}
	for _, name := range from {
		for _, v := range typed[name] {
			if v = clean(v); v != "" {
				out = append(out, v)
			}
		}
	}
	return out
}

// checkCondition refuses a condition on a question that does not come before.
func (q *question) checkCondition(i int, before []question) error {
	if q.Show == nil {
		return nil
	}
	en, fr := fmt.Sprintf("Question %d (“%s”): ", i+1, q.name()), fmt.Sprintf("Question %d (« %s ») : ", i+1, q.name())
	if n := len(q.Show.Rules); n > maxRules {
		return problem("questions",
			fmt.Sprintf("%s%d conditions; the limit is %d. Remove %d.", en, n, maxRules, n-maxRules),
			fmt.Sprintf("%s%d conditions ; la limite est %d. Retirez-en %d.", fr, n, maxRules, n-maxRules))
	}
	for j := range q.Show.Rules {
		r := &q.Show.Rules[j]
		if !slices.Contains([]string{ruleIs, ruleIsNot, ruleContains, ruleEmpty}, r.Op) || !keyRe.MatchString(r.Question) {
			return errNotOurs
		}
		r.Value = flat(r.Value)
		if n := utf8.RuneCountInString(r.Value); n > maxRuleValue {
			return tooLong("questions", en+"the words of a condition", fr+"le texte d'une condition", n, maxRuleValue)
		}
		at := slices.IndexFunc(before, func(o question) bool { return o.ID == r.Question })
		if at < 0 {
			return problem("questions",
				en+"its condition is about a question that comes after it. Move it below that question, or remove the condition.",
				fr+"sa condition porte sur une question placée après elle. Déplacez-la sous cette question, ou retirez la condition.")
		}
		if before[at].Kind == askTitle {
			return errNotOurs
		}
	}
	return nil
}

// withoutLostRules leaves out the conditions on a question that was removed, or
// that nobody answers any more.
func withoutLostRules(all []question) {
	for i := range all {
		show := all[i].Show
		if show == nil {
			continue
		}
		kept := condition{Any: show.Any}
		for _, r := range show.Rules {
			if slices.ContainsFunc(all, func(q question) bool { return q.ID == r.Question && q.Kind != askTitle }) {
				kept.Rules = append(kept.Rules, r)
			}
		}
		if all[i].Show = &kept; len(kept.Rules) == 0 {
			all[i].Show = nil
		}
	}
}
