import type { Kind } from "./service";

const LIKELY: [RegExp, Kind][] = [
  [/e-?mail|courriel/, "email"],
  [/\b(phone|telephone|mobile|tel)\b|numero (de|ou|pour) .*(tele|joindre|appeler)/, "phone"],
  [/\b(link|url|website|web ?site|site web|site internet|lien|linkedin)\b/, "link"],
  [/\b(what|which) time\b|quelle heure|\bheure\b/, "time"],
  [
    /\b(upload|attach\w*|resume|cv|photos?|pictures?|screenshots?|files?|joindre|joignez|piece jointe|fichiers?|capture d.ecran)\b/,
    "file",
  ],
  [
    /\b(date|when|deadline|birthday|which day|what day|quand|quel jour|echeance|date limite)\b/,
    "date",
  ],
  [
    /how (satisfied|likely|easy|happy|useful)|\brate\b|\bscale\b|satisf|recommand|\bechelle\b/,
    "scale",
  ],
  [
    /\bhow (many|much)\b|\bnumber of\b|\b(budget|quantity|age|combien|quantite)\b|nombre (de|d')/,
    "number",
  ],
  [
    /what do you (need|want)|avez-vous besoin|\b(describe|description|explain|details?|message|comments?|why|tell us|what happened|pourquoi|commentaires?|decri\w*|expliqu\w*|raconte\w*|precis\w*)\b|s'est.*passe/,
    "long",
  ],
  [
    /^(do|does|did|is|are|can|could|will|would|have|has|should) |^est-ce|-(vous|tu|il|elle|on)\b.*\?/,
    "choice",
  ],
];

/** The kind a question is likely to be, from its words in English or French. */
export function guess(label: string): Kind {
  const plain = label
    .toLowerCase()
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/’/g, "'")
    .trim();
  return LIKELY.find(([words]) => words.test(plain))?.[1] ?? "short";
}
