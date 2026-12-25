import { blank, newKey, question, type Form, type Question } from "./service";

type Words = [en: string, fr: string];
type Part = Omit<Partial<Question>, "label" | "help" | "choices" | "low" | "high"> & {
  label: Words;
  help?: Words;
  choices?: Words[];
  low?: Words;
  high?: Words;
};

interface Starter {
  key: string;
  name: Words;
  about: Words;
  title: Words;
  intro: Words;
  questions: Part[];
}

const NAME: Part = { label: ["Your name", "Votre nom"], required: true };

export const STARTERS: Starter[] = [
  {
    key: "client",
    name: ["Client request", "Demande d'un client"],
    about: ["What they need, and by when", "Ce qu'il faut, et pour quand"],
    title: ["Tell us what you need", "Dites-nous ce qu'il vous faut"],
    intro: ["We read every request and answer you by email.", "Nous lisons chaque demande et vous répondons par email."],
    questions: [
      NAME,
      { kind: "long", label: ["What do you need?", "De quoi avez-vous besoin ?"], required: true },
      { kind: "date", label: ["By when?", "Pour quand ?"] },
      { kind: "phone", label: ["A phone number to reach you", "Un numéro de téléphone pour vous joindre"] },
    ],
  },
  {
    key: "internal",
    name: ["Internal request", "Demande interne"],
    about: ["A purchase, an access, some help", "Un achat, un accès, un coup de main"],
    title: ["Ask our team", "Demander à notre équipe"],
    intro: ["Each request is a card on our board.", "Chaque demande est une carte sur notre tableau."],
    questions: [
      NAME,
      {
        kind: "list",
        label: ["What is it about?", "De quoi s'agit-il ?"],
        required: true,
        choices: [["A purchase", "Un achat"], ["An access", "Un accès"], ["Help with something", "Un coup de main"], ["Something else", "Autre chose"]],
      },
      { kind: "long", label: ["What do you need, and why?", "Que vous faut-il, et pourquoi ?"], required: true },
      { kind: "date", label: ["By when?", "Pour quand ?"] },
    ],
  },
  {
    key: "event",
    name: ["Event registration", "Inscription à un événement"],
    about: ["Who comes, and how many", "Qui vient, et à combien"],
    title: ["Register for the event", "S'inscrire à l'événement"],
    intro: ["Write here the date, the place and what to bring.", "Écrivez ici la date, le lieu et ce qu'il faut apporter."],
    questions: [
      NAME,
      { kind: "number", label: ["How many people, you included?", "Combien de personnes, vous compris ?"], required: true, min: 1, max: 20 },
      {
        kind: "choices",
        label: ["What will you take part in?", "À quoi participerez-vous ?"],
        choices: [["The day", "La journée"], ["The meal", "Le repas"], ["The evening", "La soirée"]],
      },
      { label: ["Something we should know?", "Quelque chose à savoir ?"], help: ["A diet, an access to plan.", "Un régime, un accès à prévoir."] },
    ],
  },
  {
    key: "feedback",
    name: ["Feedback", "Retour d'expérience"],
    about: ["What works, and what to improve", "Ce qui va, et ce qu'on peut améliorer"],
    title: ["How did it go?", "Comment cela s'est-il passé ?"],
    intro: ["Two minutes, and we read everything.", "Deux minutes, et nous lisons tout."],
    questions: [
      { kind: "scale", label: ["How satisfied are you?", "Êtes-vous satisfait ?"], required: true, min: 1, max: 5, low: ["Not at all", "Pas du tout"], high: ["Very", "Tout à fait"] },
      { kind: "long", label: ["What went well?", "Qu'est-ce qui s'est bien passé ?"] },
      { kind: "long", label: ["What should we do better?", "Que devrions-nous mieux faire ?"] },
    ],
  },
  {
    key: "job",
    name: ["Job application", "Candidature"],
    about: ["Who they are, and their résumé", "Qui ils sont, et leur CV"],
    title: ["Apply to join us", "Postuler chez nous"],
    intro: ["We answer everybody.", "Nous répondons à tout le monde."],
    questions: [
      NAME,
      { kind: "phone", label: ["Your phone number", "Votre numéro de téléphone"] },
      { kind: "file", label: ["Your résumé", "Votre CV"], required: true, accept: ["pdf", "document"] },
      { kind: "long", label: ["Why do you want to join us?", "Pourquoi voulez-vous nous rejoindre ?"], required: true },
      { kind: "date", label: ["When could you start?", "Quand pourriez-vous commencer ?"] },
    ],
  },
  {
    key: "incident",
    name: ["Incident", "Incident"],
    about: ["What happened, where and when", "Ce qui s'est passé, où et quand"],
    title: ["Report an incident", "Signaler un incident"],
    intro: ["In an emergency, call for help first.", "En cas d'urgence, appelez d'abord les secours."],
    questions: [
      { kind: "long", label: ["What happened?", "Que s'est-il passé ?"], required: true },
      { label: ["Where?", "Où ?"], required: true },
      { kind: "date", label: ["Which day?", "Quel jour ?"], required: true },
      { kind: "time", label: ["At what time?", "À quelle heure ?"] },
      {
        kind: "choice",
        label: ["How serious is it?", "Est-ce grave ?"],
        required: true,
        choices: [["Nobody is stopped", "Personne n'est bloqué"], ["Some people are stopped", "Quelques personnes sont bloquées"], ["Everybody is stopped", "Tout le monde est bloqué"]],
      },
      { kind: "file", label: ["Photos, if you have some", "Des photos, si vous en avez"], accept: ["image"], max: 3 },
    ],
  },
];

export function startWith(s: Starter, lang: 0 | 1): Form {
  return blank({
    title: s.title[lang],
    intro: s.intro[lang],
    questions: s.questions.map((p) =>
      question({
        ...p,
        label: p.label[lang],
        help: p.help?.[lang] ?? "",
        low: p.low?.[lang] ?? "",
        high: p.high?.[lang] ?? "",
        choices: p.choices?.map((c) => ({ key: newKey(), label: c[lang] })) ?? [],
      })
    ),
  });
}
