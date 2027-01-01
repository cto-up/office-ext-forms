import { test, type Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";

export const axe = readFileSync(
  createRequire(import.meta.url).resolve("axe-core/axe.min.js"),
  "utf8"
);
export const PHONE = { width: 390, height: 844 };

/** Tests of one worker share the service: each has an address of its own. */
let n = 0;
export const email = () => `lea-${test.info().testId}-${++n}@example.com`;

export async function cards(page: Page) {
  return (await (await page.request.get("/cards")).json()) as {
    id: string;
    title: string;
    need?: string;
    text: string;
    from: string;
    who?: string[];
    files: string[];
  }[];
}

/** The path of a link: this test's service sends it on, as Office does. */
export const here = (address: string) => new URL(address).pathname;

export async function madeWith(page: Page, title: string, questions: object[], person = "ana", more: object = {}) {
  const res = await page.request.post("/run", {
    data: {
      person,
      command: "ctoup_forms_save",
      input: {
        change: JSON.stringify({
          title,
          intro: person === "zoe" ? "Dites-nous ce qu'il vous faut. Nous rappelons sous deux jours." : "Tell us what you need. We call you back within two days.",
          thanks: "We call you on Monday.",
          questions,
          ...more,
        }),
      },
    },
  });
  const { data, sentence } = (await res.json()) as { sentence: string; data?: { form: { id: string }; address: string } };
  if (!data) throw new Error(sentence);
  return { ...data, address: here(data.address) };
}

export async function violations(page: Page) {
  await page.evaluate(axe);
  return page.evaluate(async () => {
    const { violations } = await (window as any).axe.run(document, {
      runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"],
    });
    return violations.map((v: any) => `${v.id}: ${v.nodes[0].html}`);
  });
}

/** What is wrong for WCAG in the page Forms. */
export async function violationsIn(page: Page) {
  const frame = page.frames()[2];
  await frame.evaluate(axe);
  return frame.evaluate(async () =>
    (await (window as any).axe.run(document, { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"] })).violations.map(
      (v: any) => `${v.id}: ${v.nodes.map((n: any) => `${n.html} ${n.failureSummary}`).join(" ")}`
    )
  );
}
