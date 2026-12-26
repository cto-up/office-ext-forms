import { expect, test } from "vitest";
import { apply, diff } from "../panel/src/change";
import { guess } from "../panel/src/guess";
import { blank, KINDS, lengthOf, question, type Form } from "../panel/src/service";
import { STARTERS, startWith } from "../panel/src/starters";
import { en, fr } from "../panel/src/words";

const form = (...ids: string[]): Form =>
  blank({ id: "f", version: 1, title: "Ask", questions: ids.map((id) => question({ id, label: id })) });
const ids = (f: Form) => f.questions.map((q) => q.id).join("");
const copy = (f: Form): Form => JSON.parse(JSON.stringify(f));

test("two people who edit one form keep both their questions", () => {
  const base = form("a", "b", "c");
  const mine = copy(base);
  mine.questions[0].label = "Mine";
  mine.questions.push(question({ id: "m", label: "My question" }));
  const theirs = copy(base);
  theirs.title = "Theirs";
  theirs.questions[0].help = "Their help";
  theirs.questions.splice(1, 1, question({ id: "t", label: "Their question" }));

  const both = apply(theirs, diff(base, mine));
  expect(ids(both)).toBe("atcm");
  expect(both.title).toBe("Theirs");
  expect(both.questions[0]).toMatchObject({ label: "Mine", help: "Their help" });
});

test("a condition goes with the question it reads", () => {
  const base = form("a", "b", "c");
  base.questions[2].show = { any: true, rules: [{ question: "a", op: "empty" }, { question: "b", op: "is", value: "x" }] };
  const without = apply(base, { removed: ["a"] });
  expect(without.questions[1].show).toEqual({ any: true, rules: [{ question: "b", op: "is", value: "x" }] });
  expect(apply(without, { questions: [{ id: "b", kind: "title" }] }).questions[1].show).toBeNull();
  expect(apply(base, { questions: [{ id: "c", show: null }] }).questions[2].show).toBeNull();
});

test("two people who change the settings keep both their changes", () => {
  const base = form("a");
  const mine = { ...copy(base), closesAt: "2027-01-01T10:00:00Z", contact: "Ana" };
  const theirs = { ...copy(base), closesAt: "2026-12-31T10:00:00Z", maxAnswers: 10, keepFor: "30_days" as const };
  expect(diff(base, mine)).toEqual({ closesAt: "2027-01-01T10:00:00Z", contact: "Ana" });
  const quiet = { ...copy(base), follow: false, handled: "We are on it" };
  expect(diff(base, quiet)).toEqual({ follow: false, handled: "We are on it" });
  expect(apply(theirs, diff(base, mine))).toMatchObject({ closesAt: "2027-01-01T10:00:00Z", contact: "Ana", maxAnswers: 10, keepFor: "30_days" });
  // A form opened again has no date: that is sent too.
  expect(diff(mine, { ...mine, closesAt: null })).toEqual({ closesAt: null });
  expect(apply(mine, { closesAt: null }).closesAt).toBeNull();
});

test("only what changed is sent", () => {
  const base = form("a", "b");
  expect(diff(base, copy(base))).toBeUndefined();
  const mine = copy(base);
  mine.questions[1].required = true;
  expect(diff(base, mine)).toEqual({ questions: [{ id: "b", required: true }] });
  mine.questions.reverse();
  expect(diff(base, mine)?.order).toEqual(["b", "a"]);
  mine.questions.pop();
  expect(diff(base, mine)).toMatchObject({ removed: ["a"] });
});

test.each([
  ["What is your email?", "email"],
  ["Quel est votre email ?", "email"],
  ["Votre adresse e-mail", "email"],
  ["Your phone number", "phone"],
  ["Votre téléphone", "phone"],
  ["Your website", "link"],
  ["When do you need it?", "date"],
  ["At what time?", "time"],
  ["How many people come?", "number"],
  ["Combien de personnes viennent ?", "number"],
  ["What do you need?", "long"],
  ["De quoi avez-vous besoin ?", "long"],
  ["Your name", "short"],
  ["", "short"],
])("the kind of %j is proposed: %s", (label, kind) => {
  expect(guess(label)).toBe(kind);
});

test("each starter is within the limits, in both languages", () => {
  expect(STARTERS).toHaveLength(6);
  for (const s of STARTERS)
    for (const lang of [0, 1] as const) {
      const f = startWith(s, lang);
      expect(lengthOf(f.title)).toBeGreaterThan(0);
      expect(lengthOf(f.title)).toBeLessThanOrEqual(100);
      expect(f.questions.length).toBeGreaterThan(1);
      expect(new Set(f.questions.map((q) => q.id)).size).toBe(f.questions.length);
      for (const q of f.questions) {
        expect(KINDS).toContain(q.kind);
        expect(q.label).not.toBe("");
        expect(lengthOf(q.label)).toBeLessThanOrEqual(200);
      }
    }
});

test("both languages say the same things", () => {
  expect(Object.keys(fr).sort()).toEqual(Object.keys(en).sort());
});
