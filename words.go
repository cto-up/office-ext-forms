package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// words are those of the public page, in one language.
type words struct {
	Lang string

	Optional, Send, TextHint, ListHint, NumberHint, Choose string
	Email, EmailHint, Privacy, PrivacyNoName, Trap, Yes    string

	ErrorTitle, Correct, CorrectOne, Offline, Over                       string
	TooLong, TooMany, Missing, MissingPick, MissingTick, NumberWrong     string
	DateWrong, ChoiceGone, EmailMissing, EmailWrong, AnswerTooLarge      string
	TooFast, TrapFilled, ByEmail, ByNetwork, ByDay, TooLargeTitle        string
	TooLarge, Minute, Minutes, Hour, Hours, LaterTitle, Later, SentTitle string
	Thanks, Again, ClosedTitle, Closed                                   string
}

func (w words) missing(kind string) string {
	switch kind {
	case kindChoice, kindMultiChoice:
		return w.MissingPick
	case kindCheckbox:
		return w.MissingTick
	}
	return w.Missing
}

// in is a wait as people say it, never shorter than it is.
func (w words) in(d time.Duration) string {
	minutes := int(math.Ceil(d.Minutes()))
	switch {
	case minutes <= 1:
		return w.Minute
	case minutes < 60:
		return fmt.Sprintf(w.Minutes, minutes)
	case minutes == 60:
		return w.Hour
	}
	return fmt.Sprintf(w.Hours, (minutes+59)/60)
}

var english = words{
	Lang:     "en",
	Optional: "optional", Send: "Send", TextHint: "%d characters at most.", ListHint: "Pick one or more.",
	NumberHint: "Digits only, such as 12 or 3.5.", Choose: "Choose…",
	Email: "Your email address", EmailHint: "So that they can answer you.",
	Privacy:       "Your answers go to a team of %s. This page does not track you. Never type a password in a form.",
	PrivacyNoName: "Your answers go to the team that gave you this link. This page does not track you. Never type a password in a form.",
	Trap:          "Leave this empty", Yes: "Yes",
	ErrorTitle: "To correct", Correct: "Not sent yet: %d answers need a correction.", CorrectOne: "Not sent yet: one answer needs a correction.",
	Offline: "You are offline. Your answers are still here: send them once you are back online.", Over: "%d too many",
	TooLong: "This is %d characters; the limit is %d. Take off %d.", TooMany: "You picked %d; the limit is %d. Remove %d.",
	Missing: "Answer this question.", MissingPick: "Pick an answer.", MissingTick: "Tick this box to go on.",
	NumberWrong: "Type a number with digits, such as 12 or 3.5.", DateWrong: "Give a full date, such as 2027-03-31.",
	ChoiceGone:   "This choice is no longer offered. Pick another one.",
	EmailMissing: "Type your email address, so that they can answer you.", EmailWrong: "Type a full email address, such as lea@example.com.",
	AnswerTooLarge: "Your answers are %d KB in all; the limit is %d KB. Shorten the longest one.",
	TooFast:        "Not sent yet: this page checks that no robot fills it. Look at your answers, then select Send again.",
	TrapFilled:     "Not sent yet: something filled a field that is hidden from people. It is empty again. Select Send again.",
	ByEmail:        "Not sent yet: this email address has sent %d answers within an hour, the limit. Your answers are still here: send them %s.",
	ByNetwork:      "Not sent yet: your network has sent %d answers within an hour, the limit. Your answers are still here: send them %s.",
	ByDay:          "Not sent yet: %d answers arrived within a day, the limit. Your answers are still here: send them %s.",
	TooLargeTitle:  "This is too long", TooLarge: "What you sent is over %d KB. Go back: your answers are still there. Shorten the longest one, then send again.",
	Minute: "in 1 minute", Minutes: "in %d minutes", Hour: "in 1 hour", Hours: "in %d hours",
	LaterTitle: "Try again in a minute", Later: "This form cannot be shown right now. If you were sending your answers, go back: they are still there.",
	SentTitle: "Your answers are sent", Thanks: "Thank you. The team has your request.", Again: "Send another answer",
	ClosedTitle: "This form is closed", Closed: "It takes no answers, or its address is not complete. Ask whoever gave you the link.",
}

var french = words{
	Lang:     "fr",
	Optional: "facultatif", Send: "Envoyer", TextHint: "%d caractères au plus.", ListHint: "Une ou plusieurs réponses.",
	NumberHint: "En chiffres, comme 12 ou 3,5.", Choose: "Choisir…",
	Email: "Votre adresse email", EmailHint: "Pour pouvoir vous répondre.",
	Privacy:       "Vos réponses vont à une équipe de %s. Cette page ne vous suit pas. Ne tapez jamais un mot de passe dans un formulaire.",
	PrivacyNoName: "Vos réponses vont à l'équipe qui vous a donné ce lien. Cette page ne vous suit pas. Ne tapez jamais un mot de passe dans un formulaire.",
	Trap:          "Laissez ce champ vide", Yes: "Oui",
	ErrorTitle: "À corriger", Correct: "Pas encore envoyé : %d réponses sont à corriger.", CorrectOne: "Pas encore envoyé : une réponse est à corriger.",
	Offline: "Vous êtes hors ligne. Vos réponses sont toujours là : envoyez-les une fois la connexion revenue.", Over: "%d de trop",
	TooLong: "Cela fait %d caractères ; la limite est %d. Retirez-en %d.", TooMany: "Vous en avez choisi %d ; la limite est %d. Retirez-en %d.",
	Missing: "Répondez à cette question.", MissingPick: "Choisissez une réponse.", MissingTick: "Cochez cette case pour continuer.",
	NumberWrong: "Tapez un nombre en chiffres, comme 12 ou 3,5.", DateWrong: "Donnez une date complète, comme 2027-03-31.",
	ChoiceGone:   "Ce choix n'est plus proposé. Prenez-en un autre.",
	EmailMissing: "Tapez votre adresse email, pour pouvoir vous répondre.", EmailWrong: "Tapez une adresse email complète, comme lea@example.com.",
	AnswerTooLarge: "Vos réponses font %d Ko en tout ; la limite est %d Ko. Raccourcissez la plus longue.",
	TooFast:        "Pas encore envoyé : cette page vérifie qu'aucun robot ne la remplit. Relisez vos réponses, puis sélectionnez Envoyer à nouveau.",
	TrapFilled:     "Pas encore envoyé : un champ que personne ne voit a été rempli. Il est vide à nouveau. Sélectionnez Envoyer encore une fois.",
	ByEmail:        "Pas encore envoyé : cette adresse email a envoyé %d réponses en une heure, la limite. Vos réponses sont toujours là : envoyez-les %s.",
	ByNetwork:      "Pas encore envoyé : votre réseau a envoyé %d réponses en une heure, la limite. Vos réponses sont toujours là : envoyez-les %s.",
	ByDay:          "Pas encore envoyé : %d réponses sont arrivées en un jour, la limite. Vos réponses sont toujours là : envoyez-les %s.",
	TooLargeTitle:  "C'est trop long", TooLarge: "Votre envoi dépasse %d Ko. Revenez en arrière : vos réponses y sont toujours. Raccourcissez la plus longue, puis renvoyez.",
	Minute: "dans 1 minute", Minutes: "dans %d minutes", Hour: "dans 1 heure", Hours: "dans %d heures",
	LaterTitle: "Réessayez dans une minute", Later: "Ce formulaire ne peut pas s'afficher pour l'instant. Si vous envoyiez vos réponses, revenez en arrière : elles y sont toujours.",
	SentTitle: "Vos réponses sont envoyées", Thanks: "Merci. L'équipe a votre demande.", Again: "Envoyer une autre réponse",
	ClosedTitle: "Ce formulaire est fermé", Closed: "Il ne prend pas de réponses, ou son adresse n'est pas complète. Demandez à la personne qui vous a donné le lien.",
}

func wordsIn(lang string) words {
	if strings.HasPrefix(strings.ToLower(lang), "fr") {
		return french
	}
	return english
}

// spoken is the first of a browser's languages, best first, that the page has.
func spoken(accept string) words {
	for l := range strings.SplitSeq(accept, ",") {
		if l = strings.ToLower(strings.TrimSpace(l)); strings.HasPrefix(l, "en") || strings.HasPrefix(l, "fr") {
			return wordsIn(l)
		}
	}
	return english
}
