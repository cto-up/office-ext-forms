package main

import (
	"fmt"
	"math"
	"strconv"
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
	Thanks, Again, ClosedTitle, Closed, Shut                             string
	NoMore, AskGiver, AskThem                                            string

	Anonymous, As, AsYou, Turned, ByYou                string
	MembersTitle, Members, MembersNoName, OpenInOffice string

	Months                                                           []string
	LaterWhy, ContinueLater, PrivateLink, Copy, Copied, CopyByHand   string
	DraftAbout, DraftAgain, KeepAgain, DraftBack, DraftChanged       string
	DraftFiles                                                       string
	NothingYet, ByDrafts, GoneTitle, Gone                            string
	States                                                           map[string]string
	RequestTitle, Where, Messages, You, Team, WriteTeam, SendMessage string
	MessageSent, ByMessages, ManyMessages                            string
	FollowAbout, FollowDone, FollowUntil, FollowLatest               string

	Untitled, RankingHint, GridHint, MostHint, Between, AtLeast, AtMost string
	Place, PhoneWrong, LinkWrong, TimeWrong, RankingWrong, MissingLine  string
	AnswerTooLong                                                       string

	// FileKinds are the kinds an author picks from.
	FileKinds                                               map[string]string
	MB, OneFile, ManyFiles, FileLarge, FileKind, FileEmpty  string
	FileName, FilesMany, FilesLarge, MissingFile, PickAgain string
	RemoveFile, NoRoom, Sending, NotSent                    string
}

func (w words) missing(q ask) string {
	switch q.as {
	case askChoice, askChoices, askList, askScale:
		return w.MissingPick
	case askTick:
		return w.MissingTick
	case askRanking:
		return w.RankingWrong
	case askGrid:
		return w.MissingLine
	case askFile:
		return w.MissingFile
	case askEmail:
		if q.Reply {
			return w.EmailMissing
		}
	}
	return w.Missing
}

// between says the numbers a question takes, "" when it takes all.
func (w words) between(low, high *float64) string {
	plain := func(n *float64) string { return strconv.FormatFloat(*n, 'f', -1, 64) }
	switch {
	case low != nil && high != nil:
		return fmt.Sprintf(w.Between, plain(low), plain(high))
	case low != nil:
		return fmt.Sprintf(w.AtLeast, plain(low))
	case high != nil:
		return fmt.Sprintf(w.AtMost, plain(high))
	}
	return ""
}

// day is a date as people write it.
func (w words) day(at time.Time) string {
	at = at.UTC()
	n := strconv.Itoa(at.Day())
	if w.Lang == "fr" && n == "1" {
		n = "1er"
	}
	return fmt.Sprintf("%s %s %d", n, w.Months[at.Month()-1], at.Year())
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
	ClosedTitle: "This form is closed", Shut: "Closed", Closed: "It takes no answers, or its address is not complete. Ask whoever gave you the link.",
	NoMore: "It takes no more answers.", AskGiver: "For a question, ask whoever gave you the link.", AskThem: "For a question, ask: %s",
	Anonymous: "This form is anonymous. The team reads the answers without your name, your address or the time you sent yours, once there are %d. It reads what you write as it is: do not say who you are in it.",
	As:        "You answer as %s. The team that made this form sees it.", AsYou: "You answer with your Office account. The team that made this form sees who you are.",
	Turned:       "Not sent yet: who sees the answers has changed. Read it above the questions, then select Send again.",
	ByYou:        "Not sent yet: you have sent %d answers within an hour, the limit. Your answers are still here: send them %s.",
	MembersTitle: "This form is for members", Members: "Only the members of %s answer it, signed in to Office.", MembersNoName: "Only the members of the organization answer it, signed in to Office.",
	OpenInOffice: "Open it in Office",
	Untitled:     "Form", RankingHint: "Give each one a place: 1 is the first.", GridHint: "Pick one answer a line.", MostHint: "Pick %d at most.",
	Between: "Type a number from %s to %s.", AtLeast: "Type a number of %s or more.", AtMost: "Type a number of %s or less.", Place: "Place",
	PhoneWrong: "Type a phone number with digits, such as +44 20 7946 0958.", LinkWrong: "Type a full web address, such as https://example.com.",
	TimeWrong: "Give a time, such as 14:30.", RankingWrong: "Give each one a place, and each place once.", MissingLine: "Pick an answer on each line.",
	AnswerTooLong: "Your answers are %d characters in all; the limit is %d. Take %d off the longest one.",
	FileKinds:     map[string]string{fileImage: "images", filePDF: "PDF", fileDocument: "documents (Word, text)", fileSheet: "spreadsheets (Excel, CSV)", fileZip: "ZIP archives"},
	MB:            "MB", OneFile: "1 file of %s MB at most: %s.", ManyFiles: "%d files at most, of %s MB each: %s.",
	FileLarge: "“%s” is %s MB; the limit is %s MB. Give a smaller one.", FileKind: "“%s” is not of a kind this form takes. It takes %s.",
	FileEmpty: "“%s” is empty. Pick it again, or another one.", FileName: "The name of this file is %d characters; the limit is %d. Take off %d.",
	FilesMany: "You gave %d files; the limit is %d. Remove %d.", FilesLarge: "Your files are too large. Go back: your answers are still there. A form takes %d files at most, of %s MB each.",
	MissingFile: "Add a file.", PickAgain: "Pick your files again: this browser does not keep them.", RemoveFile: "Remove %s",
	NoRoom:  "Not sent yet: too many files wait for this team at the moment. Your answers are still here: send them in an hour, or without a file.",
	Sending: "Sending… Leave this page open.", NotSent: "Not sent: this page did not reach the form. Your answers are still here. Check your connection, then select Send again.",
	Months:   strings.Fields("January February March April May June July August September October November December"),
	LaterWhy: "Your answers are lost if this page is closed.", ContinueLater: "Continue later",
	PrivateLink: "Your private link", Copy: "Copy", Copied: "Copied.", CopyByHand: "Not copied: the link is selected, copy it by hand.",
	DraftAbout: "It opens this form with your answers, on any device, until %s. Then they are erased, as they are once you send them. Anyone who has the link can read your answers.",
	DraftAgain: "What you type from now on is not in it yet.", KeepAgain: "Keep my changes too",
	DraftBack: "Your answers are here again. Nothing is sent yet.", DraftFiles: "Files are not kept: pick them again when you come back.", DraftChanged: "The form changed meanwhile: check it before you send.",
	NothingYet: "There is nothing to keep yet: answer a question first.",
	ByDrafts:   "Not kept: this form keeps %d unfinished answers a day here, the limit. Your answers are still on this page: send them, or try again tomorrow.",
	GoneTitle:  "This link does not work", Gone: "It is not complete, or it ended: what it opened is erased. Ask whoever gave you the form.",
	States:       map[string]string{stateReceived: "Received", stateHandled: "Being handled", stateDone: "Done"},
	RequestTitle: "Your request", Where: "Where it is", Messages: "Messages", You: "You", Team: "The team", WriteTeam: "Write to the team", SendMessage: "Send the message",
	MessageSent:  "Your message is sent. If the team answers, you read it here.",
	ByMessages:   "Not sent yet: this request has %d messages from you within a day, the limit. Your message is still here: send it %s.",
	ManyMessages: "Not sent: this request has %d messages, the limit. Send a new request.",
	FollowAbout:  "Keep it: it is the only way back to this page, where you follow your request and write to the team. No email is sent to you. Anyone who has the link can read this page.",
	FollowDone:   "It works until %d days after your request is done.", FollowUntil: "It works until %s.", FollowLatest: "It works until %d days after your request is done, and until %s at the latest.",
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
	ClosedTitle: "Ce formulaire est fermé", Shut: "Fermé", Closed: "Il ne prend pas de réponses, ou son adresse n'est pas complète. Demandez à la personne qui vous a donné le lien.",
	NoMore: "Il ne prend plus de réponses.", AskGiver: "Pour une question, demandez à la personne qui vous a donné le lien.", AskThem: "Pour une question, demandez à : %s",
	Anonymous: "Ce formulaire est anonyme. L'équipe lit les réponses sans votre nom, votre adresse ni l'heure de votre envoi, une fois qu'il y en a %d. Elle lit ce que vous écrivez tel quel : n'y dites pas qui vous êtes.",
	As:        "Vous répondez en tant que %s. L'équipe qui a fait ce formulaire le voit.", AsYou: "Vous répondez avec votre compte Office. L'équipe qui a fait ce formulaire voit qui vous êtes.",
	Turned:       "Pas encore envoyé : ce que l'équipe voit de vous a changé. Lisez-le au-dessus des questions, puis sélectionnez Envoyer à nouveau.",
	ByYou:        "Pas encore envoyé : vous avez envoyé %d réponses en une heure, la limite. Vos réponses sont toujours là : envoyez-les %s.",
	MembersTitle: "Ce formulaire est réservé aux membres", Members: "Seuls les membres de %s y répondent, connectés à Office.", MembersNoName: "Seuls les membres de l'organisation y répondent, connectés à Office.",
	OpenInOffice: "L'ouvrir dans Office",
	Untitled:     "Formulaire", RankingHint: "Donnez une place à chacun : 1 est le premier.", GridHint: "Une réponse par ligne.", MostHint: "%d réponses au plus.",
	Between: "Tapez un nombre de %s à %s.", AtLeast: "Tapez un nombre de %s ou plus.", AtMost: "Tapez un nombre de %s ou moins.", Place: "Place",
	PhoneWrong: "Tapez un numéro de téléphone en chiffres, comme +33 1 23 45 67 89.", LinkWrong: "Tapez une adresse web complète, comme https://exemple.fr.",
	TimeWrong: "Donnez une heure, comme 14:30.", RankingWrong: "Donnez une place à chacun, et chaque place une seule fois.", MissingLine: "Choisissez une réponse à chaque ligne.",
	AnswerTooLong: "Vos réponses font %d caractères en tout ; la limite est %d. Retirez-en %d à la plus longue.",
	FileKinds:     map[string]string{fileImage: "images", filePDF: "PDF", fileDocument: "documents (Word, texte)", fileSheet: "feuilles de calcul (Excel, CSV)", fileZip: "archives ZIP"},
	MB:            "Mo", OneFile: "1 fichier de %s Mo au plus : %s.", ManyFiles: "%d fichiers au plus, de %s Mo chacun : %s.",
	FileLarge: "« %s » fait %s Mo ; la limite est %s Mo. Donnez-en un plus petit.", FileKind: "« %s » n'est pas d'un type que ce formulaire prend. Il prend : %s.",
	FileEmpty: "« %s » est vide. Choisissez-le à nouveau, ou un autre.", FileName: "Le nom de ce fichier fait %d caractères ; la limite est %d. Retirez-en %d.",
	FilesMany: "Vous avez donné %d fichiers ; la limite est %d. Retirez-en %d.", FilesLarge: "Vos fichiers sont trop lourds. Revenez en arrière : vos réponses y sont toujours. Un formulaire prend %d fichiers au plus, de %s Mo chacun.",
	MissingFile: "Ajoutez un fichier.", PickAgain: "Choisissez à nouveau vos fichiers : ce navigateur ne les garde pas.", RemoveFile: "Retirer %s",
	NoRoom:  "Pas encore envoyé : trop de fichiers attendent pour cette équipe en ce moment. Vos réponses sont toujours là : envoyez-les dans une heure, ou sans fichier.",
	Sending: "Envoi… Laissez cette page ouverte.", NotSent: "Pas envoyé : cette page n'a pas pu joindre le formulaire. Vos réponses sont toujours là. Vérifiez votre connexion, puis sélectionnez Envoyer à nouveau.",
	Months:   strings.Fields("janvier février mars avril mai juin juillet août septembre octobre novembre décembre"),
	LaterWhy: "Vos réponses sont perdues si cette page est fermée.", ContinueLater: "Continuer plus tard",
	PrivateLink: "Votre lien privé", Copy: "Copier", Copied: "Copié.", CopyByHand: "Pas copié : le lien est sélectionné, copiez-le à la main.",
	DraftAbout: "Il ouvre ce formulaire avec vos réponses, sur n'importe quel appareil, jusqu'au %s. Elles sont ensuite effacées, comme elles le sont dès que vous les envoyez. Toute personne qui a le lien peut lire vos réponses.",
	DraftAgain: "Ce que vous tapez à partir de maintenant n'y est pas encore.", KeepAgain: "Garder aussi mes changements",
	DraftBack: "Vos réponses sont de retour. Rien n'est encore envoyé.", DraftFiles: "Les fichiers ne sont pas gardés : choisissez-les à nouveau à votre retour.", DraftChanged: "Le formulaire a changé entre-temps : vérifiez-le avant d'envoyer.",
	NothingYet: "Il n'y a encore rien à garder : répondez d'abord à une question.",
	ByDrafts:   "Pas gardé : ce formulaire garde ici %d réponses non terminées par jour, la limite. Vos réponses sont toujours sur cette page : envoyez-les, ou réessayez demain.",
	GoneTitle:  "Ce lien ne fonctionne pas", Gone: "Il n'est pas complet, ou il a pris fin : ce qu'il ouvrait est effacé. Demandez à la personne qui vous a donné le formulaire.",
	States:       map[string]string{stateReceived: "Reçue", stateHandled: "En cours", stateDone: "Terminée"},
	RequestTitle: "Votre demande", Where: "Où elle en est", Messages: "Messages", You: "Vous", Team: "L'équipe", WriteTeam: "Écrire à l'équipe", SendMessage: "Envoyer le message",
	MessageSent:  "Votre message est envoyé. Si l'équipe répond, vous le lirez ici.",
	ByMessages:   "Pas encore envoyé : cette demande a %d messages de vous en un jour, la limite. Votre message est toujours là : envoyez-le %s.",
	ManyMessages: "Pas envoyé : cette demande a %d messages, la limite. Envoyez une nouvelle demande.",
	FollowAbout:  "Gardez-le : c'est le seul moyen de revenir à cette page, où vous suivez votre demande et écrivez à l'équipe. Aucun email ne vous est envoyé. Toute personne qui a le lien peut lire cette page.",
	FollowDone:   "Il fonctionne jusqu'à %d jours après la fin de votre demande.", FollowUntil: "Il fonctionne jusqu'au %s.", FollowLatest: "Il fonctionne jusqu'à %d jours après la fin de votre demande, et jusqu'au %s au plus tard.",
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
