package main

import (
	"cmp"
	"math"
	"slices"
	"strconv"
)

// maxLatest is how many of the latest texts a summary has for one question.
const maxLatest = 5

// block is the summary of one question.
type block struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	As    string `json:"as"`
	// Gone says that the form no longer asks it, or not like this.
	Gone     bool    `json:"gone,omitempty"`
	Answered int     `json:"answered"`
	Counts   []count `json:"counts,omitempty"`
	// Lines are those of a grid.
	Lines   []line   `json:"lines,omitempty"`
	Average *float64 `json:"average,omitempty"`
	Lowest  *float64 `json:"lowest,omitempty"`
	Highest *float64 `json:"highest,omitempty"`
	// Quoted has what strangers wrote, the latest first.
	Quoted *latest `json:"quoted,omitempty"`
}

type latest struct {
	Texts []string `json:"texts"`
}

// count is how often a choice was picked. Share is in percent of the answers to
// the question, and Place the average place in a ranking.
type count struct {
	Label string  `json:"label"`
	N     int     `json:"n"`
	Share int     `json:"share"`
	Place float64 `json:"place,omitempty"`
}

type line struct {
	Label    string  `json:"label"`
	Answered int     `json:"answered"`
	Counts   []count `json:"counts"`
}

// tally is what the answers to one question add up to.
type tally struct {
	id, as, label string
	answered      int
	picked        map[[2]string]int
	places        map[string]int
	// choices and rows are those of the answers, with their words as they were.
	choices, rows        []choice
	sum, lowest, highest float64
	numbers              int
	texts                []string
}

func addChoice(all []choice, c choice) []choice {
	if _, ok := labelOf(all, c.Key); ok {
		return all
	}
	return append(all, c)
}

func (t *tally) add(v value) {
	t.answered++
	if v.As == askScale && v.Number != nil {
		n := strconv.FormatFloat(*v.Number, 'f', -1, 64)
		v.Picks = []pick{{choice: choice{n, n}}}
	}
	for i, p := range v.Picks {
		row := ""
		if p.Line != nil {
			row = p.Line.Key
			t.rows = addChoice(t.rows, *p.Line)
		}
		t.picked[[2]string{row, p.Key}]++
		t.places[p.Key] += i + 1
		t.choices = addChoice(t.choices, p.choice)
	}
	if n := v.Number; n != nil {
		if t.numbers++; t.numbers == 1 {
			t.lowest, t.highest = *n, *n
		}
		t.sum, t.lowest, t.highest = t.sum+*n, min(t.lowest, *n), max(t.highest, *n)
	}
	if v.Picks == nil && v.Number == nil && v.As != askTick && len(t.texts) < maxLatest {
		t.texts = append(t.texts, v.Shown)
	}
}

// tallies has one for each question, and kind of question, of the answers.
type tallies []*tally

func (t tallies) of(id, as string) *tally {
	if i := slices.IndexFunc(t, func(o *tally) bool { return o.id == id && o.as == as }); i >= 0 {
		return t[i]
	}
	return nil
}

func (t *tallies) add(a answer) {
	for _, v := range a.Values {
		one := t.of(v.ID, v.As)
		if one == nil {
			one = &tally{id: v.ID, as: v.As, label: v.Label, picked: map[[2]string]int{}, places: map[string]int{}}
			*t = append(*t, one)
		}
		one.add(v)
	}
}

func hundredth(n float64) float64 { return math.Round(n*100) / 100 }

func share(n, of int) int { return int(math.Round(100 * float64(n) / float64(max(of, 1)))) }

// counts has the choices as they are asked now, then those that are gone.
func (t *tally) counts(row string, now []choice, of int) (out []count) {
	all := slices.Clone(now)
	for _, c := range t.choices {
		if t.picked[[2]string{row, c.Key}] > 0 {
			all = addChoice(all, c)
		}
	}
	for _, c := range all {
		n := t.picked[[2]string{row, c.Key}]
		one := count{Label: c.Label, N: n, Share: share(n, of)}
		if t.as == askRanking && n > 0 {
			one.Place = hundredth(float64(t.places[c.Key]) / float64(n))
		}
		out = append(out, one)
	}
	if t.as == askRanking {
		last := func(c count) float64 { return cmp.Or(c.Place, math.Inf(1)) }
		slices.SortStableFunc(out, func(a, b count) int { return cmp.Compare(last(a), last(b)) })
	}
	return out
}

func (t *tally) block(q ask) block {
	b := block{ID: t.id, Label: q.Label, As: t.as, Answered: t.answered}
	switch t.as {
	case askChoice, askChoices, askList, askRanking:
		b.Counts = t.counts("", q.Choices, t.answered)
	case askScale:
		low, high := q.scale()
		if q.as == "" {
			low, high = int(t.lowest), int(t.highest)
		}
		var steps []choice
		for n := low; n <= high; n++ {
			steps = append(steps, choice{strconv.Itoa(n), strconv.Itoa(n)})
		}
		b.Counts = t.counts("", steps, t.answered)
	case askGrid:
		rows := slices.Clone(q.Rows)
		for _, r := range t.rows {
			rows = addChoice(rows, r)
		}
		for _, r := range rows {
			n := 0
			for at, picked := range t.picked {
				if at[0] == r.Key {
					n += picked
				}
			}
			b.Lines = append(b.Lines, line{r.Label, n, t.counts(r.Key, q.Choices, n)})
		}
	case askNumber, askTick: // how many answered says it for a box to tick
	default:
		b.Quoted = &latest{append([]string{}, t.texts...)}
	}
	if t.numbers > 0 {
		average := hundredth(t.sum / float64(t.numbers))
		b.Average, b.Lowest, b.Highest = &average, &t.lowest, &t.highest
	}
	return b
}

// blocks are in the order of the form, then what it no longer asks.
func (t tallies) blocks(f form, asks []ask) []block {
	out := []block{}
	for _, q := range asks {
		if q.as == askTitle || q.Reply {
			continue
		}
		one := t.of(q.ID, q.as)
		if one == nil {
			one = &tally{id: q.ID, as: q.as}
		}
		out = append(out, one.block(q))
	}
	for _, one := range t {
		if slices.ContainsFunc(asks, func(q ask) bool { return q.ID == one.id && q.as == one.as && !q.Reply }) {
			continue
		}
		b := one.block(ask{question: question{Label: one.label}})
		b.Gone = !slices.ContainsFunc(f.Questions, func(q question) bool { return q.ID == one.id && (q.Kind == one.as || q.Kind == askField) })
		out = append(out, b)
	}
	return out
}
