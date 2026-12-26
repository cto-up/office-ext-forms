import { isFrench } from "../src/words";

/** As the service says it, and as the manifest of the app takes it. */
export const MAX_MESSAGE = 2000;
const MAX_DAY = 10;

export const en = {
  nobody: "Nobody follows this card with a private link. A card has one when it comes from a form whose Settings say so.",
  follows: (from: string) => `${from} follows this request with a private link.`,
  sees: "They read what you write here when they open it: no email is sent. They never see the column, the people or the comments of the card.",
  messages: "Messages",
  none: "No message yet.",
  them: "Their answer",
  team: "Your team",
  write: "Write to them",
  send: "Send",
  sending: "Sending… It takes up to a minute.",
  sent: "On their page",
  edit: "Write it again",
  readOnly: "You can read this card, not change it.",
  failed: "Not sent. Your text is still here: try again.",
  reasons: {
    person: "Not sent: only a person of the team writes to them. Read it, then send it yourself.",
    empty: "Not sent: it is empty.",
    long: `Not sent: the limit is ${MAX_MESSAGE} characters.`,
    day: `Not sent: ${MAX_DAY} messages a day is the limit for one request. Send it tomorrow.`,
    full: "Not sent: this request has as many messages as it may.",
    ended: "Not sent: their private link ended, or their answers were erased.",
  } as Record<string, string>,
};

export const fr: typeof en = {
  nobody: "Personne ne suit cette carte avec un lien privé. Une carte en a un quand elle vient d'un formulaire dont les Réglages le prévoient.",
  follows: (from) => `${from} suit cette demande avec un lien privé.`,
  sees: "Cette personne lit ce que vous écrivez ici quand elle ouvre son lien : aucun email n'est envoyé. Elle ne voit jamais la colonne, les personnes ni les commentaires de la carte.",
  messages: "Messages",
  none: "Aucun message pour l'instant.",
  them: "Sa réponse",
  team: "Votre équipe",
  write: "Lui écrire",
  send: "Envoyer",
  sending: "Envoi… Cela prend jusqu'à une minute.",
  sent: "Sur sa page",
  edit: "La réécrire",
  readOnly: "Vous pouvez lire cette carte, pas la modifier.",
  failed: "Pas envoyé. Votre texte est toujours là : réessayez.",
  reasons: {
    person: "Pas envoyé : seule une personne de l'équipe lui écrit. Relisez, puis envoyez vous-même.",
    empty: "Pas envoyé : le message est vide.",
    long: `Pas envoyé : la limite est de ${MAX_MESSAGE} caractères.`,
    day: `Pas envoyé : ${MAX_DAY} messages par jour, c'est la limite pour une demande. Envoyez-le demain.`,
    full: "Pas envoyé : cette demande a autant de messages que possible.",
    ended: "Pas envoyé : son lien privé a pris fin, ou ses réponses ont été effacées.",
  },
};

export const wordsIn = (locale: string) => (isFrench(locale) ? fr : en);
