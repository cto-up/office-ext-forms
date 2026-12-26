package main

import (
	"cmp"
	"fmt"
	"regexp"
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

// Who may answer. toPublic is anybody with the link; the others are signed in,
// and Office says who they are.
const (
	toPublic  = "public"
	toMembers = "members"
	toTeams   = "teams"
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
	// maxTeams is how many teams may answer, beside the form's own.
	maxTeams = 20
	maxTeam  = 40
	maxSites = 10
	// maxSite is for the address of a site, in characters.
	maxSite = 200
	// group is how many anonymous answers come out together, and the fewest that
	// are read at all: nobody is told from the others by when their answer came.
	group = 5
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
	// Audience is who may answer, and Teams those of toTeams beside the form's own.
	Audience string   `json:"audience"`
	Teams    []string `json:"teams"`
	// Anonymous keeps nothing of who answers.
	Anonymous bool `json:"anonymous"`
	// Sites are the origins whose pages may show the form.
	Sites []string `json:"sites"`
}

var usual = settings{Destination: toCards, KeepFor: keepYear, Follow: true, Audience: toPublic, Teams: []string{}, Sites: []string{}}

// followed says whether an answer gets a private link: without a card, nothing
// would ever change on it.
func (s settings) followed() bool {
	return s.Follow && s.Destination == toCards && s.Audience == toPublic
}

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
	if err := f.checkAudience(); err != nil {
		return err
	}
	if files > 0 && f.Destination == toAnswers {
		return problem("destination",
			"This form asks for files, and a file needs a card to be on. Let each answer make a card, or remove the questions of the kind File.",
			"Ce formulaire demande des fichiers, et un fichier a besoin d'une carte. Laissez chaque réponse créer une carte, ou retirez les questions du type Fichier.")
	}
	return nil
}

var teamRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func (f *form) checkAudience() error {
	f.Audience = cmp.Or(f.Audience, usual.Audience)
	f.Teams, f.Sites = append([]string{}, f.Teams...), append([]string{}, f.Sites...)
	if !slices.Contains([]string{toPublic, toMembers, toTeams}, f.Audience) {
		return errNotOurs
	}
	if n := len(f.Teams); n > maxTeams {
		return problem("teams",
			fmt.Sprintf("%d teams may answer; the limit is %d. Take off %d, or let all members answer.", n, maxTeams, n-maxTeams),
			fmt.Sprintf("%d équipes peuvent répondre ; la limite est %d. Retirez-en %d, ou laissez répondre tous les membres.", n, maxTeams, n-maxTeams))
	}
	if slices.ContainsFunc(f.Teams, func(t string) bool { return len(t) > maxTeam || !teamRe.MatchString(t) }) {
		return errNotOurs
	}
	if n := len(f.Sites); n > maxSites {
		return problem("sites",
			fmt.Sprintf("The form is on %d websites; the limit is %d. Remove %d.", n, maxSites, n-maxSites),
			fmt.Sprintf("Le formulaire est sur %d sites ; la limite est %d. Retirez-en %d.", n, maxSites, n-maxSites))
	}
	for i, s := range f.Sites {
		if n := utf8.RuneCountInString(s); n > maxSite {
			return tooLong("sites", "The address of a website", "L'adresse d'un site", n, maxSite)
		}
		if f.Sites[i] = strings.ToLower(s); !siteRe.MatchString(f.Sites[i]) {
			return problem("sites",
				fmt.Sprintf("“%s” is not the address of a website. Give how it starts, such as https://www.example.com, with nothing after it.", flat(s)),
				fmt.Sprintf("« %s » n'est pas l'adresse d'un site. Donnez son début, comme https://www.exemple.fr, sans rien après.", flat(s)))
		}
	}
	if !f.Anonymous {
		return nil
	}
	if f.Destination != toAnswers {
		return problem("anonymous",
			"This form is anonymous, and a card says when it was made. Have the answers only kept under Answers.",
			"Ce formulaire est anonyme, et une carte dit quand elle a été créée. Gardez les réponses seulement sous Réponses.")
	}
	if f.MaxAnswers > 0 && f.MaxAnswers < group {
		return problem("maxAnswers",
			fmt.Sprintf("An anonymous form closes after %d answers or more, not %d: with fewer, one could guess who answered.", group, f.MaxAnswers),
			fmt.Sprintf("Un formulaire anonyme se ferme après %d réponses ou plus, pas %d : avec moins, on devinerait qui a répondu.", group, f.MaxAnswers))
	}
	for i, q := range f.Questions {
		if q.Kind == askEmail || q.Kind == askPhone {
			return problem("questions",
				fmt.Sprintf("Question %d asks for an email address or a phone number, and this form is anonymous. Remove the question, or turn Anonymous off.", i+1),
				fmt.Sprintf("La question %d demande une adresse email ou un numéro de téléphone, et ce formulaire est anonyme. Retirez-la, ou désactivez Anonyme.", i+1))
		}
	}
	return nil
}

// siteRe is an origin as a browser writes it: a name with letters of other
// languages is there in its form that starts with xn--.
var siteRe = regexp.MustCompile(`^https://[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:[0-9]{1,5})?$`)

// mayTurn says whether a form with n answers, sent or not, may become f. Those
// people were told who sees what they send.
func (f form) mayTurn(was form, n int) error {
	switch {
	case f.Anonymous == was.Anonymous || n == 0:
		return nil
	case f.Anonymous:
		return problem("anonymous",
			"Somebody already answered this form, or began to, knowing that you see who they are. It cannot become anonymous. Make another form for anonymous answers.",
			"Quelqu'un a déjà répondu à ce formulaire, ou commencé, en sachant que vous voyez qui il est. Il ne peut pas devenir anonyme. Faites un autre formulaire pour des réponses anonymes.")
	}
	return problem("anonymous",
		"Somebody already answered this form, and was promised that nobody sees who they are. It stays anonymous. Make another form to know who answers.",
		"Quelqu'un a déjà répondu à ce formulaire, avec la promesse que personne ne voit qui il est. Il reste anonyme. Faites un autre formulaire pour savoir qui répond.")
}

// answeredBy says whether the members of a team may answer inside Office. Those
// of its own always may.
func (f form) answeredBy(team string) bool {
	return f.team == team || f.Audience == toMembers || f.Audience == toTeams && slices.Contains(f.Teams, team)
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
