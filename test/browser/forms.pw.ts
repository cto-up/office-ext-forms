import { expect, test, type FrameLocator, type Page } from "@playwright/test";
import { en as enWords, fr as frWords } from "../../panel/src/words";
import { cards, email, here, madeWith, PHONE, violations, violationsIn as wrongIn } from "./help";
import { openForms } from "./office-page";

/** A form that asks fields of the board. */
const made = (page: Page, title: string, fields = ["need", "kind"]) =>
  madeWith(page, title, fields.map((field) => ({ id: field, kind: "field", field, required: true })));

/** A form with a question of each kind. */
async function everyKind(page: Page, fr = false) {
  const t = (en: string, french: string) => (fr ? french : en);
  const list = (...all: string[]) => all.map((label, i) => ({ key: `c${i}`, label }));
  const days = list(t("Monday", "Lundi"), t("Tuesday", "Mardi"), t("Wednesday", "Mercredi"));
  const questions = [
    { id: "short", kind: "short", label: t("Your name", "Votre nom"), required: true },
    { id: "long", kind: "long", label: t("What do you need?", "De quoi avez-vous besoin ?"), help: t("The more you say, the faster we answer.", "Plus vous en dites, plus vite nous répondons.") },
    { id: "part", kind: "title", label: t("How to reach you", "Comment vous joindre"), help: t("Only for this request.", "Seulement pour cette demande.") },
    { id: "phone", kind: "phone", label: t("Your phone", "Votre téléphone") },
    { id: "link", kind: "link", label: t("Your website", "Votre site web") },
    { id: "number", kind: "number", label: t("How many people?", "Combien de personnes ?"), min: 1, max: 20, required: true },
    { id: "date", kind: "date", label: t("Which day?", "Quel jour ?") },
    { id: "time", kind: "time", label: t("At what time?", "À quelle heure ?") },
    { id: "choice", kind: "choice", label: t("Is it urgent?", "Est-ce urgent ?"), choices: list(t("Yes", "Oui"), t("No", "Non")), required: true },
    { id: "choices", kind: "choices", label: t("Which days suit you?", "Quels jours vous conviennent ?"), choices: days, max: 2 },
    { id: "list", kind: "list", label: t("Your town", "Votre ville"), choices: list("Lyon", "Nantes", "Lille") },
    { id: "scale", kind: "scale", label: t("How easy was it?", "Était-ce facile ?"), min: 0, max: 10, low: t("Hard", "Difficile"), high: t("Easy", "Facile"), required: true },
    { id: "ranking", kind: "ranking", label: t("What matters most?", "Qu'est-ce qui compte le plus ?"), choices: list(t("Price", "Le prix"), t("Speed", "La vitesse"), t("Care", "Le soin")) },
    { id: "grid", kind: "grid", label: t("When are you there?", "Quand êtes-vous là ?"), rows: days, choices: list(t("Morning", "Matin"), t("Afternoon", "Après-midi"), t("Never", "Jamais")), required: true },
    { id: "file", kind: "file", label: t("Your plans", "Vos plans"), max: 2, accept: ["image", "pdf"] },
    { id: "field", kind: "field", field: "kind" },
  ];
  return madeWith(page, t("Ask for a garden", "Demander un jardin"), questions, fr ? "zoe" : "ana");
}

/** The questions, as they are in the editor. */
const labels = (app: FrameLocator) =>
  app.getByRole("textbox", { name: "Question", exact: true }).evaluateAll((all) => all.map((e) => (e as HTMLTextAreaElement).value));

for (const [width, dark] of [[1280, false], [1280, true], [390, false], [390, true]] as const)
  test(`a form made in Office is tried, shared, and answered: a card each time, at ${width} px${dark ? ", dark" : ""}`, async ({
    page,
    context,
  }) => {
    const before = (await cards(page)).length;
    await page.setViewportSize({ width, height: 844 });
    await page.emulateMedia({ colorScheme: dark ? "dark" : "light" });
    const app = await openForms(page, { dark });
    await app.getByRole("button", { name: "New form" }).click();
    await app.getByLabel("Type your first question").fill("What do you need?");
    await page.keyboard.press("Enter");
    const title = app.getByRole("textbox", { name: "Title", exact: true });
    await expect(title).toBeFocused();
    await page.keyboard.type("Ask for a garden");

    await app.getByRole("textbox", { name: "Question" }).click();
    await page.keyboard.press("Enter");
    await page.keyboard.type("What is your email?");
    await expect(app.getByRole("combobox", { name: /Kind of answer/ })).toHaveValue("email");
    await expect(app.getByRole("checkbox", { name: "You answer them at this address" })).toBeChecked();
    await page.keyboard.press("Enter");
    await page.keyboard.type("How big is it?");
    await app.getByRole("combobox", { name: "Kind of answer", exact: true }).selectOption({ label: "Short text" });

    await app.getByRole("button", { name: "Try it" }).click();
    await expect(app.getByRole("textbox", { name: /What do you need/ })).toBeFocused();
    await app.getByRole("textbox", { name: /What do you need/ }).fill("Three trees");
    await app.getByRole("button", { name: "Send" }).click();
    await expect(app.getByText("Type your email address, so that")).toBeVisible();
    const address = app.locator('input[type="email"]');
    await expect(address).toBeFocused();
    await expect(app.getByRole("textbox", { name: /What do you need/ })).toHaveValue("Three trees");
    const mine = email();
    await address.fill(mine);
    await page.keyboard.press("Enter");
    await expect(app.getByText(`Test: Ask for a garden: ${mine}`)).toBeVisible();
    await expect(app.getByRole("heading", { name: "Your answers are sent" })).toBeVisible();
    expect(await cards(page)).toHaveLength(before + 1);
    await app.getByRole("button", { name: "Delete it" }).click();
    await expect(app.getByText("Test card deleted")).toBeVisible();
    expect(await cards(page)).toHaveLength(before);

    await app.getByRole("button", { name: "Share" }).click();
    await expect(app.getByText("Link copied")).toBeVisible();
    await expect(app.getByRole("img", { name: "QR code of the link" })).toBeVisible();
    const link = await app.getByLabel("Link to the form").inputValue();

    const visitor = await context.newPage();
    await visitor.setViewportSize(PHONE);
    await visitor.emulateMedia({ colorScheme: dark ? "dark" : "light" });
    await visitor.goto(here(link));
    await expect(visitor).toHaveTitle("Ask for a garden – Test");
    await visitor.getByLabel(/What do you need/).fill("A bench");
    const theirs = email();
    await visitor.getByLabel(/What is your email/).fill(theirs);
    await visitor.getByRole("button", { name: "Send" }).click();
    await expect(visitor.getByRole("heading", { name: "Your answers are sent" })).toBeFocused();
    await expect
      .poll(async () => (await cards(page)).find((c) => c.from === theirs))
      .toMatchObject({ title: `Ask for a garden: ${theirs}`, text: expect.stringContaining("A bench") });
  });

for (const width of [1280, PHONE.width])
  test(`a form is sent to people by the keyboard, and answered by who gets it, at ${width} px`, async ({ page, context }) => {
    await page.setViewportSize({ width, height: 844 });
    const { form, address } = await madeWith(page, "Choose your lunch", [{ id: "a", kind: "short", label: "What" }]);
    const app = await openForms(page, { path: form.id, chat: { kind: "person", id: "zoe", name: "Zoe" } });
    await app.getByRole("button", { name: "Share" }).focus();
    await page.keyboard.press("Enter");
    const toPeople = app.getByRole("button", { name: "Send to people…" });
    await page.evaluate(() => (window.picksNobody = true));
    await toPeople.focus();
    await page.keyboard.press("Enter");
    await expect.poll(() => page.evaluate(() => window.picksNobody)).toBe(false);
    await page.keyboard.press("Enter");
    const said = app.getByText("Sent: they have a message from you, with a link.");
    await expect(said).toBeVisible();
    await app.getByRole("button", { name: "Send to Zoe" }).click();
    await expect.poll(() => page.evaluate(() => window.sent.length)).toBe(2);
    const path = `answer/${form.id}/sent`;
    const sales = { kind: "team", id: "t2", name: "Sales" };
    expect(await page.evaluate(() => window.sent)).toEqual([
      { to: [{ kind: "person", id: "ben", name: "Ben Okafor" }, sales], path },
      { to: [{ kind: "person", id: "zoe", name: "Zoe" }], path },
    ]);
    expect(await wrongIn(page)).toEqual([]);

    // A public form is answered at its address, by another team too.
    const ben = await context.newPage();
    const theirs = await openForms(ben, { person: "ben", team: "team-2", path });
    await expect(theirs.getByRole("heading", { name: "Choose your lunch" })).toBeVisible();
    await expect(theirs.getByRole("button", { name: "Edit this form" })).toHaveCount(0);
    await theirs.getByRole("button", { name: "Answer the form" }).click();
    await expect.poll(() => ben.evaluate(() => window.links.map((l) => new URL(l).pathname))).toEqual([address]);
  });

test("who may not answer a form that was sent reads why, and nothing of it", async ({ page }) => {
  const { form } = await madeWith(page, "Salaries of the garden", [{ id: "a", kind: "short", label: "What" }], "ana", { audience: "teams", teams: ["team-1"] });
  const app = await openForms(page, { person: "ben", team: "team-2", path: `answer/${form.id}/sent` });
  await expect(app.getByText("This form is for some teams only.")).toBeVisible();
  await expect(app.getByText("Salaries")).toHaveCount(0);
});

const three = (page: Page) =>
  madeWith(page, "Order", ["One", "Two", "Three"].map((label) => ({ id: label.toLowerCase(), kind: "short", label })));

test("questions move with the keyboard, and it is said", async ({ page }) => {
  const { form } = await three(page);
  const app = await openForms(page, { path: form.id });
  await app.getByRole("textbox", { name: "Question", exact: true }).first().focus();
  const down = app.getByRole("button", { name: "Move down" });
  await down.focus();
  await page.keyboard.press("Enter");
  await expect(app.getByText("“One” is now 2 of 3")).toBeAttached();
  await expect(down).toBeFocused();
  await page.keyboard.press("Enter");
  expect(await labels(app)).toEqual(["Two", "Three", "One"]);
  await page.keyboard.press("Enter");
  expect(await labels(app)).toEqual(["Two", "Three", "One"]);
});

test("questions move with a drag, and stay with Escape", async ({ page }) => {
  const { form } = await three(page);
  const app = await openForms(page, { path: form.id });
  const handles = app.locator(".handle");
  await expect(handles).toHaveCount(3);
  const drag = async (from: number, to: number) => {
    const a = (await handles.nth(from).boundingBox())!;
    const b = (await app.locator("li[data-id]").nth(to).boundingBox())!;
    await page.mouse.move(a.x + 20, a.y + 20);
    await page.mouse.down();
    await page.mouse.move(a.x + 20, to < from ? b.y + 5 : b.y + b.height - 5, { steps: 5 });
    await expect(app.locator("li:is(.before, .after)")).toHaveCount(1);
  };
  await drag(2, 0);
  await page.mouse.up();
  expect(await labels(app)).toEqual(["Three", "One", "Two"]);
  await drag(0, 2);
  await page.mouse.up();
  expect(await labels(app)).toEqual(["One", "Two", "Three"]);
  await drag(0, 1);
  await page.keyboard.press("Escape");
  await page.mouse.up();
  expect(await labels(app)).toEqual(["One", "Two", "Three"]);
});

test("questions move with a finger", async ({ browser, baseURL, page, browserName }) => {
  test.skip(browserName !== "chromium", "only Chromium lets a test move a finger");
  const { form } = await three(page);
  const context = await browser.newContext({ baseURL, hasTouch: true, isMobile: true, viewport: PHONE });
  const phone = await context.newPage();
  const app = await openForms(phone, { path: form.id });
  const handle = app.locator(".handle").first();
  const a = (await handle.boundingBox())!;
  expect(Math.min(a.width, a.height)).toBeGreaterThanOrEqual(44);
  const b = (await app.locator("li[data-id]").nth(2).boundingBox())!;
  const finger = await context.newCDPSession(phone);
  const touch = (type: "touchStart" | "touchMove" | "touchEnd", y?: number) =>
    finger.send("Input.dispatchTouchEvent", { type, touchPoints: y === undefined ? [] : [{ x: a.x + 20, y }] });
  await touch("touchStart", a.y + 20);
  for (const part of [0.3, 0.6, 1]) await touch("touchMove", a.y + 20 + (b.y + b.height - 5 - a.y - 20) * part);
  await expect(app.locator("li.after")).toHaveCount(1);
  await touch("touchEnd");
  await expect.poll(() => labels(app)).toEqual(["Two", "Three", "One"]);
  await context.close();
});

test("two people edit one form, and keep each other's questions", async ({ page, context }) => {
  const { form } = await three(page);
  const app = await openForms(page, { path: form.id });
  const other = await context.newPage();
  const theirs = await openForms(other, { person: "ben", path: form.id });
  await app.getByRole("textbox", { name: "Question", exact: true }).nth(0).fill("One, by Ana");
  await theirs.getByRole("button", { name: "Add a question" }).click();
  await other.keyboard.type("Ben's");
  await expect(theirs.getByText("Saved", { exact: true })).toBeVisible();
  await expect(app.getByText("Saved", { exact: true })).toBeVisible();
  const all = ["One, by Ana", "Two", "Three", "Ben's"];
  for (const [p, a] of [[page, app], [other, theirs]] as const) {
    await p.evaluate(() => window.refresh());
    await expect.poll(() => labels(a)).toEqual(all);
  }
});

for (const width of [390, 1280])
  for (const dark of [false, true])
    test(`every kind of question is for everybody, ${width} ${dark ? "dark" : "light"}`, async ({ page, context }) => {
      const { address, form } = await everyKind(page);
      await page.setViewportSize({ width, height: 844 });
      await page.emulateMedia({ colorScheme: dark ? "dark" : "light" });
      await page.goto(address);
      expect(await violations(page)).toEqual([]);
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
      await page.locator("[data-send]").click();
      await expect(page.getByRole("alert")).toContainText("6 answers need a correction");
      expect(await violations(page)).toEqual([]);

      const office = await context.newPage();
      await office.setViewportSize({ width, height: 844 });
      const app = await openForms(office, { path: form.id, dark });
      const questions = app.getByRole("textbox", { name: "Question", exact: true });
      await expect(questions).toHaveCount(16);
      for (const id of ["number", "choices", "scale", "grid", "file"]) {
        await app.locator(`[data-id="${id}"] textarea`).first().click();
        await expect(app.locator(`[data-id="${id}"] .tools`)).toBeVisible();
        expect(await wrongIn(office)).toEqual([]);
      }
      expect(await office.frames()[2].evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
      await app.getByRole("button", { name: "Share" }).click();
      await expect(app.getByRole("dialog")).toBeVisible();
      expect(await wrongIn(office)).toEqual([]);
      await app.getByRole("button", { name: "Close" }).click();
      await app.getByRole("button", { name: "All forms" }).click();
      await app.getByRole("button", { name: "New form" }).click();
      expect(await wrongIn(office)).toEqual([]);
    });

test("the answer to every kind of question is on the card", async ({ page }) => {
  const { address } = await everyKind(page);
  await page.goto(address);
  await page.getByLabel("Your name").fill("Léa");
  await page.getByLabel("How many people?").fill("4");
  await page.getByLabel("Yes").check();
  await page.getByRole("radio", { name: "10", exact: true }).check();
  await page.getByLabel("Price").selectOption("2");
  await page.getByLabel("Speed").selectOption("1");
  await page.getByRole("combobox", { name: "Care" }).selectOption("3");
  for (const day of ["Monday", "Tuesday", "Wednesday"])
    await page.getByRole("group", { name: day }).or(page.getByRole("radiogroup", { name: day })).getByRole("radio", { name: "Morning" }).check();
  const mine = email();
  await page.getByLabel("Your email address").fill(mine);
  await page.getByRole("button", { name: "Send" }).click();
  await expect(page.getByRole("heading", { name: "Your answers are sent" })).toBeVisible();
  const card = async () => (await cards(page)).find((c) => c.from === mine)?.text ?? "";
  await expect.poll(card).toContain("Your name\n> Léa");
  const text = await card();
  for (const said of ["How many people?\n> 4", "10 / 10", "Monday: Morning", "1. Speed"]) expect(text).toContain(said);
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
    .evaluateAll((all) => all.filter((e) => e.checkVisibility() && e.getBoundingClientRect().height < 44).length);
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

test("the page to answer weighs under 100 KB, and is usable in 2 seconds on slow 4G", async ({ page, browserName }) => {
  test.skip(browserName !== "chromium", "only Chromium can play a slow network");
  const { address } = await everyKind(page);
  const net = await page.context().newCDPSession(page);
  await net.send("Network.enable");
  await net.send("Network.setCacheDisabled", { cacheDisabled: true });
  // What Chrome's own tools call "Slow 4G", and a processor four times slower.
  await net.send("Network.emulateNetworkConditions", {
    offline: false, latency: 562.5, downloadThroughput: 180_000, uploadThroughput: 84_375,
  });
  await net.send("Emulation.setCPUThrottlingRate", { rate: 4 });
  let bytes = 0;
  net.on("Network.loadingFinished", (e) => (bytes += e.encodedDataLength));
  const began = Date.now();
  await page.goto(address, { waitUntil: "commit" });
  await page.getByRole("button", { name: "Send" }).click({ trial: true });
  const took = Date.now() - began;
  await page.waitForLoadState("load");
  console.info(`the page to answer: ${Math.round(bytes / 1000)} KB, usable in ${took} ms`);
  expect(bytes).toBeLessThan(100_000);
  if (!process.env.CI) expect(took).toBeLessThan(2000);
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

test("the page Forms on a phone, in French, keeps what Office does not take", async ({ page }) => {
  const { form } = await made(page, "Demander un jardin");
  await page.setViewportSize(PHONE);
  const app = await openForms(page, { person: "zoe", locale: "fr", path: form.id });
  const title = app.getByRole("textbox", { name: "Titre", exact: true });
  await expect(title).toHaveValue("Demander un jardin");
  await page.evaluate(() => (window.refusal = { code: "rate_limited", message: "Too many" }));
  await title.fill("Demander un beau jardin");
  await expect.poll(() => page.evaluate(() => window.unsaved)).toBe(true);
  await expect(app.getByText(frWords.notSavedYet)).toBeVisible();
  await expect(app.getByRole("alert")).toContainText(frWords.stopped);
  expect(await wrongIn(page)).toEqual([]);
  expect(await page.frames()[2].evaluate(() => document.documentElement.scrollWidth)).toBe(PHONE.width);
  await app.getByRole("button", { name: frWords.back }).click();
  await app.getByRole("option", { name: new RegExp(frWords.notSavedYet) }).click();
  await expect(title).toHaveValue("Demander un beau jardin");
  await page.evaluate(() => (window.refusal = undefined));
  await app.getByRole("button", { name: frWords.saveNow }).click();
  await expect(app.getByText(frWords.saved, { exact: true })).toBeVisible();
  await expect.poll(() => page.evaluate(() => window.unsaved)).toBe(false);
});

// Pictures for a person to look at: SHOTS=<folder> npx playwright test -g pictures
const LOOKS = [
  { width: 390, dark: false, locale: "en" },
  { width: 1280, dark: false, locale: "fr" },
  { width: 390, dark: true, locale: "fr" },
  { width: 1280, dark: true, locale: "en" },
] as const;
for (const { width, dark, locale } of LOOKS)
  test(`pictures ${width} ${dark ? "dark" : "light"} ${locale}`, async ({ page, context, browser, baseURL }) => {
    const to = process.env.SHOTS;
    test.skip(!to, "SHOTS is not set");
    let nth = 0;
    const shot = async (p: Page, what: string, fullPage = true) =>
      p.screenshot({ path: `${to}/${test.info().project.name}-${width}-${dark ? "dark" : "light"}-${++nth}-${what}.png`, fullPage });
    const fr = locale === "fr";
    const w = fr ? frWords : enWords;
    const { address, form } = await everyKind(page, fr);
    const away = await browser.newContext({ baseURL, locale, colorScheme: dark ? "dark" : "light" });
    const visitor = await away.newPage();
    await visitor.setViewportSize({ width, height: 844 });
    await visitor.goto(address);
    await shot(visitor, "public");
    await visitor.locator("input[type=file]").setInputFiles([{ name: "plan-of-the-garden.pdf", mimeType: "application/pdf", buffer: Buffer.alloc(30 << 20) }, { name: "photo.png", mimeType: "image/png", buffer: Buffer.alloc(2_400_000) }]);
    await shot(visitor, "public-files");
    await visitor.getByRole("button", { name: /plan-of-the-garden/ }).click();
    await visitor.getByRole("button", { name: /photo/ }).click();
    await visitor.locator("[data-send]").click();
    await expect(visitor.getByRole("alert")).toBeVisible();
    await shot(visitor, "public-errors");
    await away.close();

    const person = fr ? "zoe" : "ana";
    await page.setViewportSize({ width, height: width < 700 ? 844 : 900 });
    const app = await openForms(page, { person, locale, dark });
    await expect(app.getByRole("button", { name: w.newForm })).toBeVisible();
    await shot(page, "list");
    await app.getByRole("button", { name: w.newForm }).click();
    await shot(page, "new");
    await app.getByRole("button", { name: fr ? /Retour d'exp/ : /Feedback/ }).click();
    await expect(app.getByText(w.saved, { exact: true })).toBeVisible();
    await shot(page, "starter");
    await app.getByRole("textbox", { name: w.question }).first().click();
    await shot(page, "scale-open");
    await app.getByRole("button", { name: w.add }).click();
    await page.keyboard.type(fr ? "Quel est votre email ?" : "What is your email?");
    await shot(page, "proposed");
    await app.getByRole("button", { name: w.share }).click();
    await expect(app.getByRole("dialog")).toBeVisible();
    await shot(page, "share");
    await app.getByRole("dialog").getByRole("button", { name: w.try }).click();
    await expect(app.getByText(w.tryTitle)).toBeVisible();
    await app.getByRole("radio", { name: "4" }).check();
    await app.getByRole("textbox", { name: fr ? "Quel est votre email" : "What is your email" }).fill(email());
    await app.locator("[data-send]").click();
    await expect(app.getByText(w.testCard)).toBeVisible();
    await shot(page, "tried");

    await page.setViewportSize({ width, height: 5200 });
    const all = await context.newPage();
    await all.setViewportSize({ width, height: 5200 });
    const every = await openForms(all, { person, locale, dark, path: form.id });
    await expect(every.getByRole("textbox", { name: w.title, exact: true })).toBeVisible();
    await shot(all, "every-kind");
    await every.locator('[data-id="grid"] textarea').first().click();
    await shot(all, "grid-open");
    await every.locator('[data-id="file"] textarea').first().click();
    await every.getByRole("button", { name: w.showWhen }).click();
    await every.getByRole("button", { name: w.addCondition }).click();
    await every.getByRole("combobox", { name: w.conditionQuestion(2) }).selectOption({ index: 1 });
    await shot(all, "file-open");
  });
