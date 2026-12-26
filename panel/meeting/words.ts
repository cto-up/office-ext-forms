import { isFrench } from "../src/words";

export const en = {
  pick: "Pick a form for everyone here",
  pickMore: "Each person answers in this panel. You decide when the results show.",
  noForms: "Your team has no form to put here. Make one in Forms, then come back.",
  noTeam: "No form here yet. A member of the meeting's team, where Forms is installed, can add one.",
  waiting: "No form here yet. It shows as soon as somebody adds one.",
  yours: "You added this form",
  came: (n: number) => (n === 1 ? "1 answer" : `${n} answers`),
  few: "Fewer than 5 answers",
  before:
    "Everyone here then reads all the answers to this form, also those from before the meeting: what was written, without names or addresses.",
  beforeAnonymous:
    "This form is anonymous: show the results once everyone has answered. After that, new answers are added 5 at a time.",
  show: "Show the results to everyone",
  hide: "Hide the results",
  end: "Take the form out",
  results: "Results",
  fewMore: "This form is anonymous: its results show from the 5th answer on.",
  none: "No answer yet.",
};

const fr: typeof en = {
  pick: "Choisissez un formulaire pour tout le monde ici",
  pickMore: "Chacun répond dans ce panneau. Vous décidez quand les résultats s'affichent.",
  noForms: "Votre équipe n'a pas de formulaire à mettre ici. Faites-en un dans Formulaires, puis revenez.",
  noTeam: "Pas encore de formulaire ici. Un membre de l'équipe de la réunion, où Formulaires est installé, peut en ajouter un.",
  waiting: "Pas encore de formulaire ici. Il s'affiche dès que quelqu'un en ajoute un.",
  yours: "Vous avez ajouté ce formulaire",
  came: (n) => (n <= 1 ? `${n} réponse` : `${n} réponses`),
  few: "Moins de 5 réponses",
  before:
    "Tout le monde ici lit alors toutes les réponses à ce formulaire, aussi celles d'avant la réunion : ce qui a été écrit, sans nom ni adresse.",
  beforeAnonymous:
    "Ce formulaire est anonyme : montrez les résultats quand tout le monde a répondu. Ensuite, les nouvelles réponses s'ajoutent par 5.",
  show: "Montrer les résultats à tous",
  hide: "Cacher les résultats",
  end: "Retirer le formulaire",
  results: "Résultats",
  fewMore: "Ce formulaire est anonyme : ses résultats s'affichent à partir de la 5e réponse.",
  none: "Pas encore de réponse.",
};

export const wordsIn = (locale: string) => (isFrench(locale) ? fr : en);
