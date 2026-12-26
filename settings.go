package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Where the answers of a form go, and how long this service keeps them.
const (
	toCards   = "cards"
	toAnswers = "answers"

	keepMonth  = "30_days"
	keepYear   = "1_year"
	keepAlways = "until_erased"
)

const (
	maxClosing = 500
	maxContact = 200
	// maxState is for the name of each state that a request has.
	maxState = 40
	// maxAnswers is the most an author may set.
	maxAnswers = 10_000
	// farthestClose is how far ahead a form may close.
	farthestClose = 10 * 365 * 24 * time.Hour
)

// settings are what an author decides beside the questions.
type settings struct {
	Destination string `json:"destination"`
	// ClosesAt and MaxAnswers are nil and 0 for a form that stays open.
	ClosesAt   *time.Time `json:"closesAt"`
	MaxAnswers int        `json:"maxAnswers"`
	KeepFor    string     `json:"keepFor"`
	// Closing is what a closed form says, and Contact whom to ask.
	Closing string `json:"closing"`
	Contact string `json:"contact"`
	// Follow gives who sent a request a private link, where Received, Handled
	// and Done are what the author calls its states; empty is ours.
	Follow   bool   `json:"follow"`
	Received string `json:"received"`
	Handled  string `json:"handled"`
	Done     string `json:"done"`
}

var usual = settings{Destination: toCards, KeepFor: keepYear, Follow: true}

// followed says whether an answer gets a private link: without a card, nothing
// would ever change on it.
func (s settings) followed() bool { return s.Follow && s.Destination == toCards }

// closed says whether a form with n answers takes no more.
func (s settings) closed(n int, now time.Time) bool {
	return s.ClosesAt != nil && !now.Before(*s.ClosesAt) || s.MaxAnswers > 0 && n >= s.MaxAnswers
}

func (f *form) checkSettings(files int) error {
	f.Destination, f.KeepFor = cmp.Or(f.Destination, usual.Destination), cmp.Or(f.KeepFor, usual.KeepFor)
	if !slices.Contains([]string{toCards, toAnswers}, f.Destination) || !slices.Contains([]string{keepMonth, keepYear, keepAlways}, f.KeepFor) {
		return errNotOurs
	}
	f.Closing, f.Contact = visible(f.Closing), flat(f.Contact)
	f.Received, f.Handled, f.Done = flat(f.Received), flat(f.Handled), flat(f.Done)
	for _, t := range []struct {
		field, en, fr, text string
		limit               int
	}{
		{"closing", "What a closed form says", "Ce que dit un formulaire fermé", f.Closing, maxClosing},
		{"contact", "Whom to ask", "À qui demander", f.Contact, maxContact},
		{"received", "The name of the first state", "Le nom du premier état", f.Received, maxState},
		{"handled", "The name of the second state", "Le nom du deuxième état", f.Handled, maxState},
		{"done", "The name of the third state", "Le nom du troisième état", f.Done, maxState},
	} {
		if n := utf8.RuneCountInString(t.text); n > t.limit {
			return tooLong(t.field, t.en, t.fr, n, t.limit)
		}
	}
	if n := f.MaxAnswers; n < 0 || n > maxAnswers {
		return problem("maxAnswers",
			fmt.Sprintf("A form closes after 1 to %d answers, not %d. Give a number in between, or leave it empty.", maxAnswers, n),
			fmt.Sprintf("Un formulaire se ferme après 1 à %d réponses, pas %d. Donnez un nombre entre les deux, ou laissez vide.", maxAnswers, n))
	}
	if f.ClosesAt != nil && (f.ClosesAt.Year() < 2000 || time.Until(*f.ClosesAt) > farthestClose) {
		return problem("closesAt",
			fmt.Sprintf("The closing date is in the year %d; the limit is 10 years from now. Give a nearer date, or leave it empty.", f.ClosesAt.Year()),
			fmt.Sprintf("La date de fermeture est en %d ; la limite est dans 10 ans. Donnez une date plus proche, ou laissez vide.", f.ClosesAt.Year()))
	}
	if files > 0 && f.Destination == toAnswers {
		return problem("destination",
			"This form asks for files, and a file needs a card to be on. Let each answer make a card, or remove the questions of the kind File.",
			"Ce formulaire demande des fichiers, et un fichier a besoin d'une carte. Laissez chaque réponse créer une carte, ou retirez les questions du type Fichier.")
	}
	return nil
}

// closedSays is what a closed form answers a visitor.
func (f form) closedSays(w words) (lang, text, ask string) {
	lang, text, ask = f.lang, strings.TrimSpace(f.Closing), w.AskGiver
	if text == "" {
		lang, text = w.Lang, w.NoMore
	}
	if to := strings.TrimSpace(f.Contact); to != "" {
		ask = fmt.Sprintf(w.AskThem, to)
	}
	return lang, text, ask
}
