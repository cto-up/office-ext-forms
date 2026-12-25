package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func when(any bool, rules ...rule) *condition { return &condition{Any: any, Rules: rules} }

var yesNo = []choice{{"yes", "Yes"}, {"no", "No"}}

func urgent(more ...question) []question {
	return append([]question{
		{ID: "urgent", Kind: askChoice, Label: "Is it urgent?", Choices: yesNo, Required: true},
		{ID: "bywhen", Kind: askDate, Label: "By when?", Required: true, Show: when(false, rule{"urgent", ruleIs, "yes"})},
	}, more...)
}

func TestARuleReadsAnAnswer(t *testing.T) {
	for _, c := range []struct {
		op, value string
		given     []string
		want      bool
	}{
		{ruleIs, "yes", []string{"yes"}, true}, {ruleIs, "yes", []string{"no"}, false}, {ruleIs, "yes", nil, false},
		{ruleIs, " LYON", []string{"Lyon "}, true}, {ruleIs, "b", []string{"a", "b"}, true},
		{ruleIsNot, "yes", []string{"no"}, true}, {ruleIsNot, "yes", []string{"yes"}, false}, {ruleIsNot, "yes", nil, true},
		{ruleContains, "tree", []string{"Two Trees"}, true}, {ruleContains, "tree", []string{"A bench"}, false}, {ruleContains, "tree", nil, false},
		{ruleEmpty, "", nil, true}, {ruleEmpty, "", []string{"a"}, false},
	} {
		if got := (rule{"a", c.op, c.value}).holds(c.given); got != c.want {
			t.Errorf("%v %s %q: %v", c.given, c.op, c.value, got)
		}
	}
	yes, no := rule{"a", ruleIs, "a"}, rule{"a", ruleIs, "b"}
	given := map[string][]string{"a": {"a"}}
	if when(false, yes, no).holds(given) || !when(true, yes, no).holds(given) || !when(false, yes, yes).holds(given) || when(true, no, no).holds(given) {
		t.Error("all and any")
	}
}

func TestTheServiceComputesTheConditions(t *testing.T) {
	r := newRig(t)
	id := r.made(urgent(question{ID: "why", Kind: askShort, Label: "Why that day?", Show: when(false, rule{"bywhen", ruleEmpty, ""}), Required: true})...).Form.ID
	if got := r.send(id, url.Values{"q-urgent": {"yes"}, inputEmail: {lea}}); got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.body, `id="q-bywhen-error"`) {
		t.Error("a question that is asked was not required:", got.Code)
	}
	// Whatever the browser says, the answer to a question nobody asked is dropped.
	if got := r.send(id, url.Values{"q-urgent": {"no"}, "q-bywhen": {"2027-03-31"}, "q-why": {"Because"}, inputEmail: {lea}}); got.Code != http.StatusSeeOther {
		t.Fatal(got.Code, got.body)
	}
	if n := r.count(`SELECT count(*) FROM {prefix}_answers WHERE told::text LIKE '%2027%'`); n != 0 {
		t.Error("the answer to a hidden question is kept")
	}
	r.deliver()
	text := r.office.Cards()[0].Description()
	hasNot(t, "the card", text, "By when?", "2027")
	// A hidden question has no answer for those after it.
	has(t, "the card", text, "Why that day?\n> Because")
}

func TestAConditionReadsEachKind(t *testing.T) {
	asks := form{Questions: []question{
		{ID: "rank", Kind: askRanking, Label: "R", Choices: yesNo}, {ID: "grid", Kind: askGrid, Label: "G", Choices: yesNo, Rows: many(2)},
		{ID: "scale", Kind: askScale, Label: "S"}, of("terms", false), {ID: "file", Kind: askFile, Label: "F"},
	}}.asks(boardFields, english)
	asks[4].sent = []sentFile{{Name: "plan.pdf"}}
	typed := url.Values{"q-rank-yes": {"1"}, "q-grid-c1": {"no"}, "q-scale": {"3"}, "q-terms": {"yes"}}
	for i, want := range []string{"1", "no", "3", "yes", "plan.pdf"} {
		if got := asks[i].given(typed); len(got) != 1 || got[0] != want {
			t.Errorf("%s: %q", asks[i].ID, got)
		}
	}
}

func TestConditionsHaveLimits(t *testing.T) {
	of := func(n int, value string) form {
		q := question{ID: "b", Kind: askShort, Show: &condition{}}
		for range n {
			q.Show.Rules = append(q.Show.Rules, rule{"a", ruleIs, value})
		}
		return form{Questions: []question{{ID: "a", Kind: askShort}, q}}
	}
	refusedOver(t, "conditions", maxRules, func(n int) form { return of(n, "x") })
	refusedOver(t, "the words of a condition", maxRuleValue, func(n int) form { return of(1, strings.Repeat("é", n)) })
}

func TestConditionsMakeNoLoop(t *testing.T) {
	a, b := question{ID: "a", Kind: askShort, Label: "A"}, question{ID: "b", Kind: askShort, Label: "B"}
	on := func(q question, id string) question { q.Show = when(false, rule{id, ruleIs, "x"}); return q }
	for name, qs := range map[string][]question{
		"itself": {on(a, "a")}, "one after it": {on(a, "b"), b}, "each other": {on(a, "b"), on(b, "a")}, "the title of a part": {{ID: "a", Kind: askTitle}, on(b, "a")},
		"a comparison nobody knows": {a, {ID: "b", Kind: askShort, Show: when(false, rule{"a", "over", "x"})}},
	} {
		f := form{Questions: qs}
		if f.check(nil, form{}) == nil {
			t.Error("a condition on", name, "was taken")
		}
	}
	f := form{Questions: []question{a, on(b, "a")}}
	if err := f.check(nil, form{}); err != nil {
		t.Error(err)
	}
	// Somebody moves a question while somebody else sets a condition on it.
	if f, _ = (change{Order: []string{"b", "a"}}).apply(f); f.check(nil, form{}) == nil {
		t.Error("a move put a question before the one it waits for")
	}
}

func TestAConditionGoesWithItsQuestion(t *testing.T) {
	f := form{Questions: urgent(question{ID: "c", Kind: askShort, Show: when(true, rule{"urgent", ruleIs, "no"}, rule{"bywhen", ruleEmpty, ""})})}
	f, err := change{Removed: []string{"urgent"}}.apply(f)
	if err != nil || len(f.Questions) != 2 || f.Questions[0].Show != nil || len(f.Questions[1].Show.Rules) != 1 || !f.Questions[1].Show.Any {
		t.Fatalf("%+v %v", f.Questions, err)
	}
	c := must1(readChange(`{"questions":[{"id":"c","show":{"rules":[{"question":"bywhen","op":"is","value":"x"}]}}]}`))
	if f, err = c.apply(f); err != nil || f.Questions[1].Show.Any || f.Questions[1].Show.Rules[0].Op != ruleIs {
		t.Errorf("another condition: %+v %v", f.Questions[1].Show, err)
	}
	if f, err = must1(readChange(`{"questions":[{"id":"c","show":null}]}`)).apply(f); err != nil || f.Questions[1].Show != nil {
		t.Errorf("no condition: %+v %v", f.Questions[1].Show, err)
	}
}

// The address to answer is always asked.
func TestTheAddressHasNoCondition(t *testing.T) {
	asks := form{Questions: urgent(question{ID: "mail", Kind: askEmail, Label: "Email", Reply: true, Show: when(false, rule{"urgent", ruleIs, "no"})})}.asks(nil, english)
	if _, wrong, _ := readAnswer(url.Values{"q-urgent": {"yes"}, "q-bywhen": {"2027-03-31"}}, asks, english); wrong["q-mail"] == "" {
		t.Error("an answer nobody can reply to was taken")
	}
}
