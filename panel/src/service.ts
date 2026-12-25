/** What the commands of the service take and give. */
export interface Question {
  key: string;
  label: string;
  required: boolean;
}

export interface Form {
  id: string;
  version: number;
  title: string;
  intro: string;
  thanks: string;
  questions: Question[];
}

export interface Field {
  key: string;
  label: string;
  kind: string;
  /** The question as visitors see it. */
  html: string;
}

export type Reason = "email" | "network" | "day" | "robot";

export interface Counts {
  answers: number;
  waiting: number;
  refused: Partial<Record<Reason, number>>;
}

export interface OpenForm {
  form: Form;
  address?: string;
  fields: Field[];
  page: string;
  css: string;
  counts: Counts;
  limits: Record<"title" | "intro" | "thanks" | "questions", number>;
}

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

/** What the visitor typed, by the name of its input. */
export type Answers = Record<string, string[]>;

/** The part of the SDK this page uses. */
export interface Office {
  context: { locale: string; page?: { path: string } };
  run<T>(command: string, input?: unknown): Promise<T>;
  navigate(path: string): void;
  onNavigate(cb: (path: string) => void): () => void;
  onRefresh(cb: () => void): () => void;
  openLink(url: string): Promise<void>;
  setUnsaved(on: boolean): void;
}

export const refusedIn = ({ refused }: Counts) =>
  Object.values(refused).reduce((sum, n) => sum + n, 0);
