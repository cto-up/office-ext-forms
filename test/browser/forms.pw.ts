import { expect, test, type Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { openForms } from "./office-page";

const axe = readFileSync(
  createRequire(import.meta.url).resolve("axe-core/axe.min.js"),
  "utf8"
);
const PHONE = { width: 390, height: 844 };

/** Tests of one worker share the service: each has an address of its own. */
let n = 0;
const email = () => `lea-${test.info().project.name}-${++n}@example.com`;

async function cards(page: Page) {
  return (await (await page.request.get("/cards")).json()) as {
    id: string;
    title: string;
    need?: string;
    from: string;
  }[];
}

/** The path of a link: this test's service sends it on, as Office does. */
const here = (address: string) => new URL(address).pathname;

async function made(page: Page, title: string, questions = ["need", "kind"]) {
  const res = await page.request.post("/run", {
    data: {
      person: "ana",
      command: "ctoup_forms_save",
      input: {
        form: JSON.stringify({
          title,
          intro: "Tell us what you need. We call you back within two days.",
          thanks: "We call you on Monday.",
          questions: questions.map((key) => ({ key, required: true })),
        }),
      },
    },
  });
  const data = (await res.json()).data as { form: { id: string }; address: string };
  return { ...data, address: here(data.address) };
}

async function violations(page: Page) {
  await page.evaluate(axe);
  return page.evaluate(async () => {
    const { violations } = await (window as any).axe.run(document, {
      runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"],
    });
    return violations.map((v: any) => `${v.id}: ${v.nodes[0].html}`);
  });
}

test("a form made in Office is tried, shared, and answered: a card each time", async ({
  page,
  context,
}) => {
  const before = (await cards(page)).length;
  const app = await openForms(page);
  await app.getByRole("button", { name: "New form" }).click();
  await app.getByLabel("Title").fill("Ask for a garden");
  const preview = app.getByRole("complementary", { name: "What people see" });
  await expect(preview.getByRole("heading", { name: "Ask for a garden" })).toBeVisible();
  await expect(preview.getByText("Test", { exact: true })).toBeVisible();
  await app.getByRole("button", { name: "Add the question “What you need”" }).click();
  await app.getByRole("button", { name: "Remove “Message”" }).click();
  await expect(preview.getByLabel("Message")).toHaveCount(0);

  await app.getByRole("button", { name: "Try it" }).click();
  await expect(preview.getByLabel(/What you need/)).toBeFocused();
  await preview.getByLabel(/What you need/).fill("Three trees");
  await preview.getByRole("button", { name: "Send" }).click();
  await expect(preview.getByText("Type your email address, so that")).toBeVisible();
  await expect(preview.getByLabel("Your email address")).toBeFocused();
  await expect(preview.getByLabel(/What you need/)).toHaveValue("Three trees");
  const mine = email();
  await preview.getByLabel("Your email address").fill(mine);
  await preview.getByRole("button", { name: "Send" }).click();
  await expect(preview.getByText(`Test: Ask for a garden: ${mine}`)).toBeVisible();
  await expect(preview.getByText("Your answers are sent")).toBeVisible();
  expect(await cards(page)).toHaveLength(before + 1);
  await preview.getByRole("button", { name: "Delete it" }).click();
  await expect(app.getByText("Test card deleted")).toBeVisible();
  expect(await cards(page)).toHaveLength(before);

  const address = await app.getByLabel("Address to share").inputValue();
  await app.getByRole("button", { name: "Copy" }).click();
  await expect(app.getByText("Address copied")).toBeVisible();

  const visitor = await context.newPage();
  await visitor.setViewportSize(PHONE);
  await visitor.goto(here(address));
  await expect(visitor).toHaveTitle("Ask for a garden – Test");
  await visitor.getByLabel(/What you need/).fill("A bench");
  const theirs = email();
  await visitor.getByLabel("Your email address").fill(theirs);
  await visitor.getByRole("button", { name: "Send" }).click();
  await expect(visitor.getByRole("heading", { name: "Your answers are sent" })).toBeFocused();
  await expect
    .poll(async () => (await cards(page)).find((c) => c.from === theirs))
    .toMatchObject({ title: `Ask for a garden: ${theirs}`, need: "A bench" });
});

test("the public page works with a keyboard, says what to correct beside the question, and keeps what was typed", async ({
  page,
  browserName,
}) => {
  const { address } = await made(page, "Plan a visit", ["need", "kind", "days", "terms"]);
  await page.setViewportSize(PHONE);
  await page.goto(address);
  expect(await violations(page)).toEqual([]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(PHONE.width);
  const small = await page
    .locator("input:not([type=hidden], [name=website], [type=radio], [type=checkbox]), textarea, select, .pick, button")
    .evaluateAll((all) => all.filter((e) => e.getBoundingClientRect().height < 44).length);
  expect(small).toBe(0);

  // WebKit leaves boxes out of Tab unless macOS is set for it.
  const tab = browserName === "webkit" ? "Alt+Tab" : "Tab";
  await page.keyboard.press(tab);
  await expect(page.getByLabel(/What you need/)).toBeFocused();
  await page.keyboard.type("x".repeat(501));
  await expect(page.getByText("1 too many")).toBeVisible();
  await page.keyboard.press(tab);
  await page.keyboard.press("Space");
  await expect(page.getByLabel("New garden")).toBeChecked();
  await page.getByLabel("Monday").check();
  await page.getByLabel(/I am the owner/).check();
  await page.getByLabel("Your email address").fill("lea@");
  await page.keyboard.press("Enter");

  await expect(page.getByRole("alert")).toContainText("2 answers need a correction");
  await expect(page.getByLabel(/What you need/)).toBeFocused();
  await expect(page.getByLabel(/What you need/)).toHaveAccessibleDescription(/501 characters; the limit is 500. Take off 1./);
  await expect(page.getByLabel("New garden")).toBeChecked();
  await expect(page.getByLabel("Monday")).toBeChecked();
  await expect(page.getByLabel(/I am the owner/)).toBeChecked();
  await expect(page.getByLabel("Your email address")).toHaveValue("lea@");
  expect(await violations(page)).toEqual([]);
  await page.getByRole("link", { name: "Your email address" }).click();
  await expect(page.getByLabel("Your email address")).toBeFocused();
});

test("offline, nothing is sent and nothing is lost", async ({ page, context }) => {
  const { address } = await made(page, "Plan a visit", ["need"]);
  await page.goto(address);
  await page.getByLabel(/What you need/).fill("A bench");
  await page.getByLabel("Your email address").fill(email());
  await context.setOffline(true);
  await page.getByRole("button", { name: "Send" }).click();
  await expect(page.getByRole("alert")).toContainText("You are offline");
  await expect(page.getByLabel(/What you need/)).toHaveValue("A bench");
  await context.setOffline(false);
  await page.getByRole("button", { name: "Send" }).click();
  await expect(page.getByRole("heading", { name: "Your answers are sent" })).toBeVisible();
});

test("the page Forms on a phone, in French, keeps what was not saved", async ({ page }) => {
  const { form } = await made(page, "Demander un jardin");
  await page.setViewportSize(PHONE);
  const app = await openForms(page, { person: "zoe", locale: "fr", path: form.id });
  await app.getByLabel("Titre").fill("Demander un beau jardin");
  await expect(app.getByText("Non enregistré")).toBeVisible();
  await expect.poll(() => page.evaluate(() => window.unsaved)).toBe(true);
  const frame = page.frames()[1];
  expect(await frame.evaluate(() => document.documentElement.scrollWidth)).toBe(PHONE.width);
  await app.getByRole("button", { name: "Tous les formulaires" }).click();
  await app.getByRole("option", { name: /Demander un beau jardin.*Non enregistré/ }).click();
  await expect(app.getByLabel("Titre")).toHaveValue("Demander un beau jardin");
  await app.getByRole("button", { name: "Enregistrer", exact: true }).click();
  await expect(app.getByText("Enregistré", { exact: true }).first()).toBeVisible();
  await expect.poll(() => page.evaluate(() => window.unsaved)).toBe(false);
  await frame.evaluate(axe);
  const wrong = await frame.evaluate(async () =>
    (await (window as any).axe.run()).violations
      .filter((v: any) => ["serious", "critical"].includes(v.impact))
      .map((v: any) => `${v.id}: ${v.nodes[0].html}`)
  );
  expect(wrong).toEqual([]);
});

// Pictures for a person to look at: SHOTS=<folder> npx playwright test -g pictures
test("pictures", async ({ page, context }) => {
  const to = process.env.SHOTS;
  test.skip(!to, "SHOTS is not set");
  const name = (what: string) => `${to}/${test.info().project.name}-${what}.png`;
  const { address, form } = await made(page, "Ask for a garden", ["need", "budget", "by", "kind", "days", "terms"]);
  for (const width of [390, 1280]) {
    await page.setViewportSize({ width, height: 844 });
    await page.goto(address);
    await page.screenshot({ path: name(`public-${width}`), fullPage: true });
    await page.getByLabel("Your email address").fill("lea@");
    await page.getByRole("button", { name: "Send" }).click();
    await expect(page.getByRole("alert")).toBeVisible();
    await page.screenshot({ path: name(`public-errors-${width}`), fullPage: true });
  }
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto(address);
  await page.screenshot({ path: name("public-dark"), fullPage: true });
  const office = await context.newPage();
  await office.setViewportSize({ width: 1280, height: 1500 });
  const app = await openForms(office, { path: form.id });
  await expect(app.getByLabel("Title")).toBeVisible();
  await office.screenshot({ path: name("page") });
  await app.getByLabel("Title").fill("Ask for a new garden");
  await app.getByRole("button", { name: "Try it" }).click();
  const preview = app.getByRole("complementary");
  await preview.getByLabel(/What you need/).fill("Three trees");
  for (const l of ["Remove “Budget”", "Remove “For when”", "Remove “Days that suit you”"])
    await app.getByRole("button", { name: l }).click();
  await preview.getByLabel("New garden").check();
  await preview.getByLabel(/I am the owner/).check();
  await preview.getByLabel("Your email address").fill(email());
  await app.getByRole("button", { name: "Send" }).click();
  await expect(app.getByRole("button", { name: "Delete it" })).toBeVisible();
  await office.screenshot({ path: name("page-tried") });
  await office.setViewportSize({ width: 390, height: 2600 });
  await office.screenshot({ path: name("page-390") });
});
