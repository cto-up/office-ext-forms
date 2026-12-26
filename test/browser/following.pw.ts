import { expect, test, type Page } from "@playwright/test";
import { wordsIn } from "../../panel/request/words";
import { cards, email, here, madeWith, PHONE, violations, violationsIn } from "./help";
import { openForms } from "./office-page";

const QUESTIONS = [
  { id: "need", kind: "long", label: "What do you need?", required: true },
  { id: "days", kind: "choices", label: "Which days?", choices: [{ key: "mon", label: "Monday" }, { key: "tue", label: "Tuesday" }] },
  { id: "plan", kind: "file", label: "Your plans", max: 2 },
];
const linkOf = async (page: Page) => here(await page.locator(".link input[readonly]").inputValue());
const PDF = { name: "a.pdf", mimeType: "application/pdf", buffer: Buffer.from("%PDF-1.7\nA plan") };

test.beforeEach(({ page }) => page.setViewportSize(PHONE));

/** The card of an address, once it is made. */
async function cardOf(page: Page, from: string) {
  await expect.poll(async () => (await cards(page)).some((c) => c.from === from)).toBe(true);
  return (await cards(page)).find((c) => c.from === from)!.id;
}

test("answers that are not finished are found again by a private link, on another device", async ({ page, browser, baseURL }) => {
  const { address } = await madeWith(page, "Order", [...QUESTIONS, ...Array.from({ length: 8 }, (_, i) => ({ id: `more${i}`, kind: "short", label: `More ${i}` }))]);
  await page.goto(address);
  const later = page.getByRole("button", { name: "Continue later" });
  await expect(later).not.toBeInViewport();
  await page.getByLabel("What do you need?").pressSequentially("A tree");
  await expect(later).toBeInViewport({ ratio: 1 });
  await expect(page.getByText("Your answers are lost if this page is closed.")).toBeInViewport();
  await page.getByLabel("Tuesday").check();
  await page.getByLabel("Your plans").setInputFiles(PDF);
  const mine = email();
  await page.getByLabel("Your email address").fill(mine);
  expect(await violations(page)).toEqual([]);

  await later.click();
  const link = page.getByRole("textbox", { name: "Your private link" });
  await expect(link).toBeInViewport();
  await expect(page.locator(".later section")).toBeFocused();
  await expect(page.getByText("Files are not kept: pick them again when you come back.")).toBeVisible();
  expect(await violations(page)).toEqual([]);
  await expect(page.getByLabel("What do you need?")).toHaveValue("A tree");
  await expect(page.getByText("a.pdf (")).toBeVisible();
  const first = await linkOf(page);
  await page.getByRole("button", { name: "Copy" }).click();
  await expect(page.getByText("Copied.", { exact: true })).toBeVisible();
  await page.getByLabel("More 0").focus();
  await page.keyboard.press("ControlOrMeta+V");
  expect(here(await page.getByLabel("More 0").inputValue())).toBe(first);
  await page.getByRole("button", { name: "Keep my changes too" }).click();
  await expect(page.locator(".later section")).toBeFocused();
  expect(await linkOf(page)).toBe(first);

  const phone = await browser.newContext({ baseURL, locale: "en" });
  const other = await phone.newPage();
  await other.goto(first);
  await expect(other.getByText("Your answers are here again.")).toBeVisible();
  await expect(other.getByLabel("What do you need?")).toHaveValue("A tree");
  await expect(other.getByLabel("Tuesday")).toBeChecked();
  expect(here(await other.getByLabel("More 0").inputValue())).toBe(first);
  await expect(other.locator("[data-list] li")).toHaveCount(0);
  await expect(async () => {
    await other.getByRole("button", { name: "Send" }).click();
    await expect(other.getByRole("heading", { name: "Your answers are sent" })).toBeFocused({ timeout: 1000 });
  }).toPass();
  await other.goto(first);
  await expect(other.getByRole("heading", { name: "This link does not work" })).toBeVisible();
  await phone.close();
});

test("without scripts, answers wait too", async ({ page, browser, baseURL }) => {
  const { address } = await madeWith(page, "Order", QUESTIONS);
  const context = await browser.newContext({ baseURL, javaScriptEnabled: false, locale: "en" });
  const plain = await context.newPage();
  await plain.goto(address);
  await plain.getByLabel("What do you need?").fill("A tree");
  await plain.getByRole("button", { name: "Continue later" }).click();
  await plain.goto(await linkOf(plain));
  await expect(plain.getByLabel("What do you need?")).toHaveValue("A tree");
  await context.close();
});

test("whoever asked follows their request, and the team writes to them from the card", async ({ page, context }) => {
  const { address } = await madeWith(page, "Order", QUESTIONS, "ana", { handled: "The gardener is on it" });
  await page.goto(address);
  await page.getByLabel("What do you need?").fill("A tree");
  const mine = email();
  await page.getByLabel("Your email address").fill(mine);
  await expect(async () => {
    await page.getByRole("button", { name: "Send" }).click();
    await expect(page.getByRole("heading", { name: "Your answers are sent" })).toBeFocused({ timeout: 1000 });
  }).toPass();
  const link = await linkOf(page);
  // The browser is at the link: a reload, or its history, has it again.
  expect(page.url()).toContain(link.split("/").pop());
  await page.reload();
  await expect(page.getByRole("heading", { name: "Your answers are sent" })).toBeFocused();
  await page.getByRole("button", { name: "Copy" }).click();
  await expect(page.getByText("Copied.", { exact: true })).toBeVisible();
  expect(await violations(page)).toEqual([]);

  const card = await cardOf(page, mine);
  await page.request.post("/move", { data: { card, status: "IN_PROGRESS" } });
  await expect(async () => {
    await page.goto(link);
    await expect(page.locator("[aria-current=step]")).toContainText("The gardener is on it", { timeout: 500 });
  }).toPass();

  const office = await context.newPage();
  const panel = await openForms(office, { card });
  await expect(async () => {
    await office.evaluate(() => window.look());
    await expect(panel.getByText(`${mine} follows this request`)).toBeVisible({ timeout: 500 });
  }).toPass();
  await expect(panel.getByRole("button", { name: "Send" })).toBeDisabled();
  await panel.getByLabel("Write to them").fill("Which <b>tree</b>?");
  await panel.getByRole("button", { name: "Send" }).click();
  await expect(panel.getByLabel("Write to them")).toHaveValue("");
  await expect(async () => {
    await office.evaluate(() => window.look());
    await expect(panel.getByText("On their page")).toBeVisible({ timeout: 500 });
  }).toPass();
  expect(await violationsIn(office)).toEqual([]);

  await page.goto(link);
  await expect(page.getByText("Which <b>tree</b>?")).toBeVisible();
  const box = page.getByLabel("Write to the team");
  await page.getByRole("button", { name: "Send the message" }).click();
  await expect(box).toBeFocused();
  await expect(box).toHaveAccessibleDescription(/Answer this question/);
  await box.fill("x".repeat(2001));
  await expect(page.getByText("1 too many")).toBeVisible();
  await page.getByRole("button", { name: "Send the message" }).click();
  await expect(box).toHaveAccessibleDescription(/This is 2001 characters; the limit is 2000/);
  await box.fill("An oak.");
  await page.getByRole("button", { name: "Send the message" }).click();
  await expect(page.getByText("Your message is sent.")).toBeFocused();
  await expect(page.getByText("An oak.")).toBeVisible();
  expect(await violations(page)).toEqual([]);
  await office.evaluate(() => window.look());
  await expect(panel.getByText("An oak.")).toBeVisible();
});

test("a message of the team that does not go can be written again", async ({ page, context }) => {
  const { address } = await madeWith(page, "Order", QUESTIONS);
  await page.goto(address);
  await page.getByLabel("What do you need?").fill("A tree");
  const mine = email();
  await page.getByLabel("Your email address").fill(mine);
  await expect(async () => {
    await page.getByRole("button", { name: "Send" }).click();
    await expect(page.getByRole("heading", { name: "Your answers are sent" })).toBeVisible({ timeout: 1000 });
  }).toPass();
  const card = await cardOf(page, mine);
  const ops = (n: number) => [{ op: "put", id: `t${n}`, element: { type: "message", text: `Message ${n}`, status: "to_send", at: `2026-01-01T00:00:${n + 10}Z` } }];
  for (let n = 0; n < 11; n++) {
    await page.request.post("/panel", { data: { person: "ana", card, ops: ops(n) } });
    await expect.poll(async () => (await (await page.request.post("/panel", { data: { card } })).json()).elements[`t${n}`].status).not.toBe("to_send");
  }
  const panel = await openForms(await context.newPage(), { card });
  await expect(panel.getByText("10 messages a day is the limit for one request")).toBeVisible();
  await panel.getByRole("button", { name: "Write it again" }).click();
  await expect(panel.getByLabel("Write to them")).toHaveValue("Message 10");
  await expect(panel.getByText("Message 10")).toHaveCount(0);
});

// SHOTS=<folder> keeps a picture of each, for a person to look at.
for (const { width, dark, locale } of [
  { width: 390, dark: false, locale: "en" },
  { width: 1280, dark: false, locale: "fr" },
  { width: 390, dark: true, locale: "fr" },
  { width: 1280, dark: true, locale: "en" },
] as const)
  test(`private pages are for everybody, ${width} ${dark ? "dark" : "light"} ${locale}`, async ({ page, browser, baseURL }) => {
    const fr = locale === "fr";
    const person = fr ? "zoe" : "ana";
    const { address } = await madeWith(page, fr ? "Demander un jardin" : "Ask for a garden", fr ? [{ ...QUESTIONS[0], label: "De quoi avez-vous besoin ?" }] : QUESTIONS, person);
    const away = await browser.newContext({ baseURL, locale, colorScheme: dark ? "dark" : "light", viewport: { width, height: 844 } });
    const visitor = await away.newPage();
    const right = async (p: Page, what: string, wrong = violations, fullPage = true) => {
      expect(await wrong(p)).toEqual([]);
      if (p === visitor) expect(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      if (process.env.SHOTS) await p.screenshot({ path: `${process.env.SHOTS}/${test.info().project.name}-${width}-${locale}-${what}.png`, fullPage });
    };
    await visitor.goto(address);
    await visitor.locator("textarea").first().fill(fr ? "Trois arbres" : "Three trees");
    await right(visitor, "typed", violations, false);
    await visitor.locator("[name=later]").click();
    await expect(visitor.locator(".link")).toBeVisible();
    await right(visitor, "kept");
    await visitor.goto(await linkOf(visitor));
    await right(visitor, "back");
    const mine = email();
    await visitor.locator("input[type=email]").fill(mine);
    await expect(async () => {
      await visitor.locator("[data-send]").click();
      await expect(visitor.locator(".states")).toBeVisible({ timeout: 1000 });
    }).toPass();
    await right(visitor, "sent");
    const link = await linkOf(visitor);
    const card = await cardOf(page, mine);
    await page.request.post("/move", { data: { card, status: "REVIEW" } });
    await page.request.post("/panel", { data: { person, card, ops: [{ op: "put", id: "m1", element: { type: "message", status: "to_send", text: fr ? "Bonjour,\nquel arbre préférez-vous ?" : "Hello,\nwhich tree do you prefer?" } }] } });
    await expect(async () => {
      await visitor.goto(link);
      await expect(visitor.locator(".messages .ours")).toBeVisible({ timeout: 500 });
    }).toPass();
    await visitor.locator("textarea").fill(fr ? "Un chêne, s'il vous plaît." : "An oak, please.");
    await expect(async () => {
      await visitor.locator("[data-send]").click();
      await expect(visitor.locator(".notice")).toBeFocused({ timeout: 1000 });
    }).toPass();
    await right(visitor, "answered");
    await visitor.goto(`${address.replace(/[^/]+$/, "")}p-wrong`);
    await right(visitor, "gone");
    await away.close();

    await page.setViewportSize({ width, height: 844 });
    await page.request.post("/panel", { data: { person: "an agent", card, ops: [{ op: "put", id: "m2", element: { type: "message", status: "to_send", text: " " } }] } });
    await expect.poll(async () => (await (await page.request.post("/panel", { data: { card } })).json()).elements.m2.status).toBe("refused");
    const panel = await openForms(page, { person, locale, dark, card });
    await expect(panel.getByText(wordsIn(locale).reasons.empty)).toBeVisible();
    await right(page, "panel", violationsIn);
  });
