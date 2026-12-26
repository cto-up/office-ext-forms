import { withoutLost } from "./conditions";
import { question, type Form, type Question, type Settings } from "./service";

/** What somebody did to a form since they last had it, as the service takes it. */
export interface Change extends Partial<Settings> {
  id?: string;
  title?: string;
  intro?: string;
  thanks?: string;
  questions?: (Partial<Question> & { id: string })[];
  removed?: string[];
  order?: string[];
}

/** What has one value: of two changes, the last one stays. */
const PARTS = [
  "title",
  "intro",
  "thanks",
  "destination",
  "closesAt",
  "maxAnswers",
  "keepFor",
  "closing",
  "contact",
  "follow",
  "received",
  "handled",
  "done",
  "audience",
  "teams",
  "anonymous",
  "sites",
] as const;
const put = <K extends (typeof PARTS)[number]>(
  to: Partial<Pick<Form, K>>,
  part: K,
  from: Partial<Pick<Form, K>>
) => {
  if (from[part] !== undefined) to[part] = from[part];
};
const copy = <T>(v: T): T => JSON.parse(JSON.stringify(v));
const same = (a: unknown, b: unknown) =>
  JSON.stringify(a) === JSON.stringify(b);

/** What changed from one to the other, or nothing. */
export function diff(from: Form, to: Form): Change | undefined {
  const out: Change = {};
  for (const p of PARTS) if (!same(from[p], to[p])) put(out, p, copy(to));
  const was = new Map(from.questions.map((q) => [q.id, q]));
  const now = new Set(to.questions.map((q) => q.id));
  const questions = to.questions.flatMap((q) => {
    const old = was.get(q.id);
    if (!old) return [copy(q)];
    const parts = Object.entries(q).filter(
      ([part, value]) =>
        part !== "fieldLabel" && !same(old[part as keyof Question], value)
    );
    return parts.length ? [copy({ ...Object.fromEntries(parts), id: q.id })] : [];
  });
  if (questions.length) out.questions = questions;
  const removed = from.questions.map((q) => q.id).filter((id) => !now.has(id));
  if (removed.length) out.removed = removed;
  const order = to.questions.map((q) => q.id);
  const before = from.questions.map((q) => q.id).filter((id) => now.has(id));
  if (!same(before, order)) out.order = order;
  return Object.keys(out).length ? out : undefined;
}

/** The change on the form as others left it: what the service does too. */
export function apply(form: Form, c: Change = {}): Form {
  const questions = copy(form.questions);
  for (const part of c.questions ?? []) {
    const old = questions.find((q) => q.id === part.id);
    if (old) Object.assign(old, copy(part));
    else if (part.kind) questions.push(question(copy(part)));
  }
  const out = { ...form, questions: arrange(questions, c.order ?? []) };
  out.questions = withoutLost(
    out.questions.filter((q) => !c.removed?.includes(q.id))
  );
  for (const p of PARTS) put(out, p, c);
  return out;
}

/** One that order does not name stays after the one it followed. */
function arrange(all: Question[], order: string[]): Question[] {
  if (!order.length) return all;
  const out = order.flatMap((id) => all.find((q) => q.id === id) ?? []);
  all.forEach((q, i) => {
    if (out.includes(q)) return;
    out.splice(i ? out.indexOf(all[i - 1]) + 1 : 0, 0, q);
  });
  return out;
}
