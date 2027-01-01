/** What the commands of the service take and give. */
export const KINDS = [
  "short",
  "long",
  "email",
  "phone",
  "number",
  "link",
  "date",
  "time",
  "choice",
  "choices",
  "list",
  "scale",
  "ranking",
  "grid",
  "file",
  "title",
] as const;
export type Kind = (typeof KINDS)[number] | "field";

export interface Choice {
  key: string;
  label: string;
}

export interface Rule {
  question: string;
  op: "is" | "is_not" | "contains" | "empty";
  value?: string;
}

/** When a question is asked: all of the rules hold, or any of them. */
export interface Condition {
  any?: boolean;
  rules: Rule[];
}

export interface Question {
  id: string;
  kind: Kind;
  label: string;
  help: string;
  required: boolean;
  reply: boolean;
  choices: Choice[];
  rows: Choice[];
  min: number | null;
  max: number | null;
  low: string;
  high: string;
  field: string;
  fieldLabel: string;
  /** The kinds of files it takes. */
  accept: string[];
  show: Condition | null;
}

/** What an author decides beside the questions. */
export interface Settings {
  destination: "cards" | "answers";
  closesAt: string | null;
  /** 0 when it does not close by itself. */
  maxAnswers: number;
  keepFor: Keep;
  /** What a closed form says, and whom to ask. */
  closing: string;
  contact: string;
  /** Gives who sent a request a private link, with these names of its states. */
  follow: boolean;
  received: string;
  handled: string;
  done: string;
  audience: "public" | "members" | "teams";
  /** Those that answer beside the form's own, by id. */
  teams: string[];
  anonymous: boolean;
  /** The websites that show it, as origins. */
  sites: string[];
}
export type Keep = "30_days" | "1_year" | "until_erased";

export interface Form extends Settings {
  id: string;
  version: number;
  title: string;
  intro: string;
  thanks: string;
  questions: Question[];
}

/** One of the board's. */
export interface Field {
  key: string;
  label: string;
  kind: string;
  choices: Choice[] | null;
}

export type Reason = "email" | "network" | "person" | "day" | "robot" | "file" | "room" | "closed";

export interface Counts {
  answers: number;
  /** Those whose words the service still has. */
  kept: number;
  waiting: number;
  /** Answers whose card has not all their files yet. */
  files: number;
  refused: Partial<Record<Reason, number>>;
  /** An anonymous form has too few to show, and does not say how many. */
  few?: boolean;
  full?: boolean;
}

export type Limit =
  | "title"
  | "intro"
  | "thanks"
  | "questions"
  | "label"
  | "help"
  | "choices"
  | "choice"
  | "rows"
  | "columns"
  | "end"
  | "scale"
  | "state"
  | "files"
  | "fileMegabytes"
  | "rules"
  | "ruleValue"
  | "closing"
  | "contact"
  | "maxAnswers"
  | "address"
  | "teams"
  | "sites"
  | "site"
  | "group";

/** What the public page adds to the author's words. */
export type PageWord =
  | "received"
  | "handled"
  | "done"
  | "optional"
  | "send"
  | "choose"
  | "email"
  | "emailHint"
  | "privacy"
  | "sent"
  | "thanks"
  | "list"
  | "number"
  | "ranking"
  | "grid"
  | "most"
  | "oneFile"
  | "manyFiles"
  | "between"
  | "atLeast"
  | "atMost";

export interface OpenForm {
  form: Form;
  address?: string;
  fields: Field[];
  org: string;
  logo?: string;
  counts: Counts;
  limits: Record<Limit, number>;
  words: Record<PageWord, string>;
  fileKinds: Record<string, string>;
  /** Those of this person that have Forms, and the form's own. */
  teams: { id: string; name: string }[];
  team: string;
}

export type SavedForm = Pick<OpenForm, "form" | "address">;

export interface ToAnswer {
  id: string;
  title: string;
}

export type Listed = { id: string; title: string; closed: boolean } & Counts;

export interface Count {
  label: string;
  n: number;
  share: number;
  /** The average place in a ranking. */
  place?: number;
}

/** The answers to one question, added up. */
export interface Block {
  id: string;
  label: string;
  as: Kind | "tick";
  gone?: boolean;
  answered: number;
  counts?: Count[];
  lines?: { label: string; answered: number; counts: Count[] }[];
  average?: number;
  lowest?: number;
  highest?: number;
  quoted?: { texts: string[] };
}

export interface Summary {
  counts: Counts;
  summed: number;
  questions: Block[];
  anonymous?: boolean;
}

export interface Shown {
  label: string;
  text: string;
}

export interface Answered {
  id: string;
  /** Not said of an anonymous one. */
  at?: string;
  form: { id: string; title: string };
  card?: { url: string; state?: string; done?: boolean; gone?: boolean };
  quoted: { email: string; name?: string; values: Shown[] };
}

export interface SomeAnswers {
  answers: Answered[];
  total?: number;
  next?: string;
}

export interface TestCard {
  id: string;
  url: string;
  title: string;
  tag: string;
  values: Shown[];
}

export interface Tried {
  page: string;
  card?: TestCard;
  /** What a form without cards would keep. */
  answer?: Shown[];
  /** A member's answer is kept. */
  sent?: boolean;
  edit?: boolean;
  /** Nobody answers it inside Office, but at its address. */
  public?: boolean;
  title?: string;
  address?: string;
}

export interface AppFile {
  id: string;
  name: string;
  size: number;
  type: string;
}

/** A person or a team that a form is sent to. */
export interface Recipient {
  kind: "person" | "team";
  id: string;
  name: string;
}
interface From {
  chat?: { to?: Recipient };
}

/** The part of the SDK this page uses. */
export interface Office {
  context: {
    locale: string;
    page?: { path: string };
    theme: { dark: boolean };
  } & From;
  run<T>(command: string, input?: unknown): Promise<T>;
  navigate(path: string): void;
  onNavigate(cb: (path: string, from: From) => void): () => void;
  onRefresh(cb: () => void): () => void;
  onTheme(cb: (theme: { dark: boolean }) => void): () => void;
  openLink(url: string): Promise<void>;
  pickPeople(o: { max: number }): Promise<Recipient[]>;
  send(what: { to: Recipient[]; path: string }): Promise<unknown>;
  saveFile(id: string): Promise<void>;
  pickFiles(o: { max: number }): Promise<AppFile[]>;
  setUnsaved(on: boolean): void;
}

export const refusedIn = ({ refused }: Counts) =>
  Object.values(refused).reduce((sum, n) => sum + n, 0);

/** Whether it takes no more answers, as the service says it. */
export const isClosed = (f: Form, { answers, full }: Counts) =>
  (!!f.closesAt && Date.parse(f.closesAt) <= Date.now()) ||
  (f.maxAnswers > 0 && (f.anonymous ? !!full : answers >= f.maxAnswers));

/** In characters, as the service counts. */
export const lengthOf = (s: string) => [...s].length;

const LETTERS = "abcdefghijklmnopqrstuvwxyz234567";
export const newKey = () =>
  [...crypto.getRandomValues(new Uint8Array(10))]
    .map((n) => LETTERS[n % 32])
    .join("");

/** A question with all its parts: the service leaves out those that are empty. */
export const question = (q: Partial<Question>): Question => ({
  id: newKey(),
  kind: "short",
  label: "",
  help: "",
  required: false,
  reply: false,
  choices: [],
  rows: [],
  min: null,
  max: null,
  low: "",
  high: "",
  field: "",
  fieldLabel: "",
  accept: [],
  show: null,
  ...q,
});

export const blank = (more: Partial<Form> = {}): Form => ({
  id: "",
  version: 0,
  title: "",
  intro: "",
  thanks: "",
  questions: [],
  destination: "cards",
  closesAt: null,
  maxAnswers: 0,
  keepFor: "1_year",
  closing: "",
  contact: "",
  follow: true,
  received: "",
  handled: "",
  done: "",
  audience: "public",
  teams: [],
  anonymous: false,
  sites: [],
  ...more,
});
