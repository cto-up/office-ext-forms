import { expect, test, type Page } from "@playwright/test";
import { en as enWords, fr as frWords } from "../../panel/src/words";
import { email, madeWith, violationsIn } from "./help";
import { openForms } from "./office-page";

const survey = (page: Page, fr = false, more: object = {}) => {
  const t = (en: string, french: string) => (fr ? french : en);
  const list = (...all: string[]) => all.map((label, i) => ({ key: `c${i}`, label }));
  return madeWith(
    page,
    t("How was the visit?", "Comment était la visite ?"),
    [
      { id: "again", kind: "choice", label: t("Would you come again?", "Reviendriez-vous ?"), choices: list(t("Yes", "Oui"), t("No", "Non"), t("Perhaps, if the weather is good and the children come too", "Peut-être, s'il fait beau et que les enfants viennent aussi")) },
      { id: "mark", kind: "scale", label: t("Your mark", "Votre note"), min: 1, max: 5 },
      { id: "people", kind: "number", label: t("How many were you?", "Combien étiez-vous ?") },
      { id: "best", kind: "ranking", label: t("What was best?", "Qu'est-ce qui était le mieux ?"), choices: list(t("Garden", "Le jardin"), t("Guide", "Le guide")) },
      { id: "days", kind: "grid", label: t("When are you free?", "Quand êtes-vous libre ?"), rows: list(t("Monday", "Lundi"), t("Tuesday", "Mardi")), choices: list(t("Morning", "Matin"), t("Afternoon", "Après-midi"), t("Evening", "Soir")) },
      { id: "say", kind: "long", label: t("Anything to add?", "Quelque chose à ajouter ?") },
      { id: "terms", kind: "field", field: "terms" },
    ],
    fr ? "zoe" : "ana",
    more
  );
};

/** Somebody answers, on the page itself. */
async function answer(page: Page, address: string, from: string, { again = 0, mark = 4, people = "2", say = "" } = {}) {
  const visitor = await page.context().newPage();
  await visitor.goto(address);
  await visitor.locator(`[name="q-again"][value="c${again}"]`).check();
  await visitor.locator(`[name="q-mark"][value="${mark}"]`).check();
  await visitor.locator('[name="q-people"]').fill(people);
  await visitor.locator('[name="q-best-c0"]').selectOption("2");
  await visitor.locator('[name="q-best-c1"]').selectOption("1");
  await visitor.locator(`[name="q-days-c0"][value="c${again}"]`).check();
  await visitor.locator('[name="q-days-c1"][value="c1"]').check();
  await visitor.locator('[name="q-say"]').fill(say);
  await visitor.locator('[name="q-terms"]').check();
  await visitor.locator('input[type="email"]').fill(from);
  await visitor.locator("[data-send]").click();
  await expect(visitor.getByRole("heading", { level: 1 })).toHaveText(/are sent|sont envoyées/);
  await visitor.close();
}

/** The page saves at most every 5 seconds. */
const SAVED = { timeout: 15_000 };

const save = (page: Page, id: string, change: object, person = "ana") =>
  page.request.post("/run", { data: { person, command: "ctoup_forms_save", input: { change: JSON.stringify({ id, ...change }) } } });

test("the answers are read at a glance, one by one, and leave in a file", async ({ page }) => {
  const { form, address } = await survey(page);
  const app = await openForms(page, { path: `${form.id}/answers` });
  await expect(app.getByRole("heading", { name: "No answer yet" })).toBeVisible();
  const [first, second] = [email(), email()];
  await answer(page, address, first, { mark: 5, people: "3", say: "<b>Bold</b> =1+1" });
  await answer(page, address, second, { again: 1, mark: 2 });
  await page.evaluate(() => window.refresh());

  const block = (name: string) => app.getByRole("region", { name });
  await expect(block("Would you come again?")).toContainText(/Yes\s*1 · 50\s%/);
  await expect(block("Your mark")).toContainText("average 3.5, from 2 to 5");
  await expect(block("What was best?").getByRole("listitem").first()).toContainText("Guide average place 1");
  await expect(block("When are you free?").getByRole("row", { name: /Tuesday/ })).toContainText(/2 · 100\s%/);
  await expect(block("Anything to add?")).toContainText("<b>Bold</b> =1+1");
  await expect(app.getByRole("region", { name: /owner/ })).toContainText(/2 · 100\s%/);

  const row = app.getByRole("group").filter({ hasText: first });
  await expect
    .poll(async () => {
      await page.evaluate(() => window.refresh());
      return row.locator("summary").textContent();
    })
    .toContain("To plan");
  await row.locator("summary").focus();
  await page.keyboard.press("Enter");
  await expect(row.getByText("Your mark")).toBeVisible();
  await row.getByRole("button", { name: "Open the card" }).click();
  await expect.poll(() => page.evaluate(() => window.links.at(-1))).toContain("/i/");

  for (const [kind, end] of [["Excel", "xlsx"], ["CSV", "csv"]]) {
    await app.getByRole("button", { name: "Export" }).click();
    await app.getByRole("menuitem", { name: kind }).click();
    await expect(app.getByText(`2 answers are in Answers How was the visit.${end}`)).toBeVisible();
  }
  await expect.poll(() => page.evaluate(() => window.files.length)).toBe(2);
});

test("a form is closed with its author's words, and what was typed stays", async ({ page, context }) => {
  const { form, address } = await survey(page);
  const visitor = await context.newPage();
  await visitor.goto(address);
  await visitor.getByLabel("Anything to add?").fill("A long story");
  await visitor.locator('input[type="email"]').fill(email());

  const app = await openForms(page, { path: form.id });
  await app.getByRole("button", { name: "Settings", exact: true }).click();
  await expect.poll(() => page.evaluate(() => window.paths.at(-1))).toBe(`${form.id}/settings`);
  await app.getByLabel("What a closed form says").fill("The visits are over.\nSee you in spring.");
  await app.getByLabel("Whom to ask").fill("Ana, 01 23 45");
  await app.getByRole("button", { name: "Close it now" }).click();
  await expect(app.getByText(enWords.closedNow)).toBeVisible();
  await expect(app.getByText("Saved", { exact: true })).toBeVisible(SAVED);

  await visitor.locator("[data-send]").click();
  await expect(visitor.getByRole("alert")).toContainText("The visits are over.");
  await expect(visitor.getByRole("alert")).toContainText("For a question, ask: Ana, 01 23 45");
  await expect(visitor.getByLabel("Anything to add?")).toHaveValue("A long story");
  const late = await context.newPage();
  await late.goto(address);
  await expect(late.getByRole("heading", { name: "This form is closed" })).toBeVisible();
  await expect(late.getByText("See you in spring.")).toBeVisible();

  await app.getByRole("button", { name: "Open it again" }).click();
  await expect(app.getByText("Saved", { exact: true })).toBeVisible(SAVED);
  await expect.poll(async () => (await late.goto(address))!.status(), SAVED).toBe(200);

  const most = app.getByLabel("After this many answers");
  await most.fill("10001");
  await most.blur();
  await expect(app.locator(".note[role=alert]")).toContainText("1 to 10000 answers, not 10001", SAVED);
  await most.fill("10000");
  await most.blur();
  await expect(app.getByText("Saved", { exact: true })).toBeVisible(SAVED);
});

test("a person's answers are found, erased, and a form says what goes with it", async ({ page }) => {
  const mine = email();
  const title = `Visit of ${mine}`;
  const { form, address } = await survey(page, false, { destination: "answers", title });
  await answer(page, address, mine);
  await answer(page, address, mine, { say: "Again" });
  await answer(page, address, email());

  const app = await openForms(page);
  await app.getByRole("button", { name: "Find a person's answers" }).click();
  await page.keyboard.type("nobody@");
  await page.keyboard.press("Enter");
  await expect(app.locator(".note[role=alert]")).toContainText("full email address");
  await app.getByLabel("Their email address").fill(mine.toUpperCase());
  await page.keyboard.press("Enter");
  await expect(app.getByRole("heading", { name: /^2 answers from/ })).toBeFocused();
  await app.getByRole("button", { name: "Erase these 2 answers" }).click();
  await expect(app.getByRole("heading", { name: /^No answer from/ })).toBeFocused();

  await app.getByRole("button", { name: "All forms" }).click();
  await app.getByRole("option", { name: title }).click();
  await app.getByRole("button", { name: "Settings", exact: true }).click();
  const keep = app.getByLabel("Forms keeps each answer for");
  await keep.selectOption({ label: "30 days" });
  await expect(app.locator(".note[role=alert]")).toContainText("1 answer is kept now");
  await expect(keep).toHaveValue("1_year");
  await app.getByRole("button", { name: "Change", exact: true }).click();
  await expect(keep).toHaveValue("30_days");
  await expect(app.getByText("Saved", { exact: true })).toBeVisible();

  await app.getByRole("button", { name: "More for this form" }).click();
  await app.getByRole("menuitem", { name: "Delete this form" }).click();
  await expect(app.locator(".note[role=alert]")).toContainText("The 1 answer that Forms keeps is erased with it");
  await app.getByRole("button", { name: "Keep it" }).click();
  await expect(app.locator(".note[role=alert]")).toHaveCount(0);
  await app.getByRole("button", { name: "More for this form" }).click();
  await app.getByRole("menuitem", { name: "Delete this form" }).click();
  await app.locator(".note[role=alert]").getByRole("button", { name: "Delete this form" }).click();
  await expect(app.getByRole("button", { name: "New form" })).toBeVisible();
  const gone = await page.request.post("/run", { data: { person: "ana", command: "ctoup_forms_open", input: { id: form.id } } });
  expect((await gone.json()).data).toBeFalsy();
});

// SHOTS=<folder> keeps a picture of each, for a person to look at.
for (const { width, dark, locale } of [
  { width: 390, dark: false, locale: "en" },
  { width: 1280, dark: false, locale: "fr" },
  { width: 390, dark: true, locale: "fr" },
  { width: 1280, dark: true, locale: "en" },
] as const)
  test(`answers and settings are for everybody, ${width} ${dark ? "dark" : "light"} ${locale}`, async ({ page }) => {
    const fr = locale === "fr";
    const w = fr ? frWords : enWords;
    const person = fr ? "zoe" : "ana";
    const { form, address } = await survey(page, fr);
    const mine = email();
    await answer(page, address, mine, { say: fr ? "Très beau jardin, et le guide connaît chaque arbre." : "A lovely garden, and the guide knows each tree.\nSee you soon." });
    await answer(page, address, email(), { again: 2, mark: 5, people: "12", say: "Super" });
    await save(page, form.id, { removed: ["people"] }, person);
    await page.setViewportSize({ width, height: 844 });
    const right = async (what: string) => {
      // axe takes a button half under the bar at the top for a small one.
      await page.frames()[2].evaluate(() => scrollTo(0, 0));
      expect(await violationsIn(page)).toEqual([]);
      expect(await page.frames()[2].evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
      expect(await page.frames()[2].evaluate(() => [...document.querySelectorAll("main :is(input, select, summary)")].filter((e) => e.getBoundingClientRect().right > (e.closest("section, fieldset, details, form") ?? e).getBoundingClientRect().right).length)).toBe(0);
      expect(await page.frames()[2].evaluate(() => [...document.querySelectorAll("main :is(input:not([type=radio], [type=checkbox]), select, summary, nav button, .pick)")].filter((e) => e.getBoundingClientRect().height < 40).length)).toBe(0);
      if (!process.env.SHOTS) return;
      const { height } = page.viewportSize()!;
      await page.setViewportSize({ width, height: 2600 });
      await page.screenshot({ path: `${process.env.SHOTS}/${test.info().project.name}-${width}-${locale}-${what}.png` });
      await page.setViewportSize({ width, height });
    };
    const app = await openForms(page, { person, locale, dark, path: `${form.id}/answers` });
    await expect(app.getByRole("heading", { name: w.eachAnswer })).toBeVisible();
    await app.locator("details summary").first().click();
    await right("answers");
    await app.getByRole("button", { name: w.settings, exact: true }).click();
    await app.getByLabel(w.keepFor).selectOption("30_days");
    await app.getByRole("button", { name: w.closeNow }).click();
    await expect(app.getByText(w.saved, { exact: true })).toBeVisible();
    await right("settings");
    await app.getByRole("button", { name: w.back }).click();
    await app.getByRole("button", { name: w.person }).click();
    await app.getByLabel(w.personEmail).fill(mine);
    await page.keyboard.press("Enter");
    await expect(app.getByRole("button", { name: w.erase(1) })).toBeVisible();
    await right("person");
    await page.goto(address);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await page.emulateMedia({ colorScheme: dark ? "dark" : "light" });
    if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${test.info().project.name}-${width}-${locale}-closed.png` });
  });
