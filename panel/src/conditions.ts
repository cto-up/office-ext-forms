import type { Choice, Condition, Field, Question } from "./service";
import type { en } from "./words";

export type Op = "is" | "is_not" | "contains" | "empty";

/** A question that a condition may read. */
export interface Source {
  id: string;
  name: string;
  /** How it is answered: a field of the board is one of the other kinds. */
  as: string;
  choices: Choice[];
  low: number;
  high: number;
}

const FIELDS: Record<string, string> = {
  text: "long",
  multi_choice: "choices",
  checkbox: "tick",
};

export function sourceFrom(q: Question, fields: Field[]): Source | undefined {
  const field = fields.find((f) => q.kind === "field" && f.key === q.field);
  const name = q.label || field?.label || "";
  if (!name || q.kind === "title" || (q.kind === "field" && !field)) return;
  return {
    id: q.id,
    name,
    as: field ? (FIELDS[field.kind] ?? field.kind) : q.kind,
    choices: (field?.choices ?? q.choices).filter((c) => c.label.trim()),
    low: q.min ?? 1,
    high: q.max ?? 5,
  };
}

/** Those before q: so no two questions wait for each other. */
export function sourcesFor(q: Question, all: Question[], fields: Field[]): Source[] {
  const at = all.findIndex((o) => o.id === q.id);
  return all.slice(0, Math.max(at, 0)).flatMap((o) => sourceFrom(o, fields) ?? []);
}

/** The answers there are to pick from, by what the public page sends. */
export function optionsOf(s: Source, w: typeof en): Choice[] {
  if (["choice", "choices", "list"].includes(s.as)) return s.choices;
  if (s.as === "tick") return [{ key: "yes", label: w.ticked }];
  if (s.as !== "scale") return [];
  return Array.from({ length: s.high - s.low + 1 }, (_, i) => {
    const n = String(s.low + i);
    return { key: n, label: n };
  });
}

export function rulesOf(s: Source): Op[] {
  if (["file", "ranking", "grid"].includes(s.as)) return ["empty"];
  if (["short", "long", "email", "phone", "link"].includes(s.as))
    return ["is", "is_not", "contains", "empty"];
  return ["is", "is_not", "empty"];
}

/** Leaves out the conditions on a question that is not there any more. */
export function withoutLost(all: Question[]): Question[] {
  const asks = new Set(all.filter((q) => q.kind !== "title").map((q) => q.id));
  return all.map((q) => {
    if (!q.show || q.show.rules.every((r) => asks.has(r.question))) return q;
    const rules = q.show.rules.filter((r) => asks.has(r.question));
    return { ...q, show: rules.length ? { ...q.show, rules } : null };
  });
}

/** A condition in words, or nothing when one of its parts no longer holds. */
export function said(
  show: Condition,
  sources: Source[],
  w: typeof en
): string | undefined {
  const parts = show.rules.map((r) => {
    const s = sources.find((o) => o.id === r.question);
    if (!s) return;
    if (r.op === "empty") return `${w.quote(s.name)} ${w.ops.empty}`;
    const options = optionsOf(s, w);
    const value = options.length ? options.find((o) => o.key === r.value)?.label : r.value;
    return value ? `${w.quote(s.name)} ${w.ops[r.op]} ${w.quote(value)}` : undefined;
  });
  if (parts.includes(undefined)) return;
  return parts.join(show.any ? ` ${w.or} ` : ` ${w.and} `);
}
