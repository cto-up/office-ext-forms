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

export interface Form {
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

export type Reason = "email" | "network" | "day" | "robot" | "file" | "room";

export interface Counts {
  answers: number;
  waiting: number;
  /** Answers whose card has not all their files yet. */
  files: number;
  refused: Partial<Record<Reason, number>>;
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
  | "files"
  | "fileMegabytes"
  | "rules"
  | "ruleValue";

/** What the public page adds to the author's words. */
export type PageWord =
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
}

export type SavedForm = Pick<OpenForm, "form" | "address">;

export type Summary = { id: string; title: string } & Counts;

export interface TestCard {
  id: string;
  url: string;
  title: string;
  tag: string;
  values: { label: string; text: string }[];
}

export interface Tried {
  page: string;
  card?: TestCard;
}

export interface AppFile {
  id: string;
  name: string;
  size: number;
  type: string;
}

/** The part of the SDK this page uses. */
export interface Office {
  context: {
    locale: string;
    page?: { path: string };
    theme: { dark: boolean };
  };
  run<T>(command: string, input?: unknown): Promise<T>;
  navigate(path: string): void;
  onNavigate(cb: (path: string) => void): () => void;
  onRefresh(cb: () => void): () => void;
  onTheme(cb: (theme: { dark: boolean }) => void): () => void;
  openLink(url: string): Promise<void>;
  pickFiles(o: { max: number }): Promise<AppFile[]>;
  setUnsaved(on: boolean): void;
}

export const refusedIn = ({ refused }: Counts) =>
  Object.values(refused).reduce((sum, n) => sum + n, 0);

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
  ...more,
});
