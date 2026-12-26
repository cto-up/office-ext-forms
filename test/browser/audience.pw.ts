import { expect, test, type Page } from "@playwright/test";
import { en, fr } from "../../panel/src/words";
import { cards, email, madeWith, PHONE, violations, violationsIn } from "./help";
import { openForms } from "./office-page";

const NEED = { id: "need", kind: "short", label: "What do you need?", required: true };
const LONG = Array.from({ length: 12 }, (_, i) => ({ id: `more${i}`, kind: "long", label: `More ${i}` }));
const ports = (baseURL: string) => Number(new URL(baseURL).port) + 1;
const siteOf = (baseURL: string) => `https://localhost:${ports(baseURL)}`;

test.use({ ignoreHTTPSErrors: true });

/** The website, once the form in it has said its height. */
async function openSite(page: Page, baseURL: string, form: string, more = "") {
  await page.goto(`${siteOf(baseURL)}/site?form=${form}${more}`);
  const frame = page.locator("iframe");
  await expect(frame).not.toHaveCSS("height", "480px");
  return page.frameLocator("iframe");
}

const noScroll = (page: Page) =>
  page.frames()[1].evaluate(() => {
    const { scrollHeight, clientHeight, scrollWidth, clientWidth } = document.documentElement;
    return { down: scrollHeight - clientHeight, across: scrollWidth - clientWidth };
  });

for (const width of [390, 1280])
  test(`a form in a website has its height, is corrected and sent there, ${width}`, async ({ page, context, baseURL }) => {
    await page.setViewportSize({ width, height: 844 });
    const { form } = await madeWith(page, "Contact us", [NEED, ...LONG], "ana", { sites: [siteOf(baseURL!)] });
    const inside = await openSite(page, baseURL!, form.id);
    await expect(page.locator("iframe")).toHaveAttribute("title", /Contact us/);
    expect(await noScroll(page)).toEqual({ down: 0, across: 0 });
    const globals = await page.evaluate(() => {
      const clean = document.createElement("iframe");
      document.body.append(clean);
      const added = Object.keys(window).filter((k) => !(k in clean.contentWindow!) && !/^\d+$/.test(k));
      clean.remove();
      return added;
    });
    expect(globals).toEqual([]);
    expect(await violations(page)).toEqual([]);

    await inside.getByLabel("More 11").fill("A line\n".repeat(20));
    await expect.poll(() => noScroll(page)).toEqual({ down: 0, across: 0 });

    // What is wrong is far above: the website scrolls to it.
    await expect(async () => {
      await inside.getByRole("button", { name: "Send" }).click();
      await expect(inside.getByText("Answer this question.")).toBeVisible({ timeout: 1000 });
    }).toPass();
    await expect(inside.getByLabel("What do you need?")).toBeInViewport();
    await expect(inside.getByLabel("More 11")).toHaveValue(/A line/);

    await inside.getByLabel("What do you need?").fill("A fence");
    await inside.getByLabel("Your email address").fill(email());
    await inside.getByRole("button", { name: "Send" }).click();
    await expect(inside.getByRole("heading", { name: "Your answers are sent" })).toBeInViewport();
    await expect.poll(() => noScroll(page)).toEqual({ down: 0, across: 0 });
    // The link to keep is a page of its own, which no website shows.
    const link = await inside.locator(".link input[readonly]").inputValue();
    expect(link).toMatch(/\/go\/forms\/p-/);
    expect(await context.cookies()).toEqual([]);
    const kept = await page.evaluate(() => [localStorage.length, sessionStorage.length, document.cookie]);
    expect(kept).toEqual([0, 0, ""]);
  });

test("a website that is not listed gets a link in place of the form", async ({ page, baseURL }) => {
  const listed = await madeWith(page, "Contact us", [NEED], "ana", { sites: ["https://www.example.com"] });
  await page.goto(`${siteOf(baseURL!)}/site?form=${listed.form.id}&lang=fr`);
  const link = page.getByRole("link", { name: "Ouvrir le formulaire" });
  await expect(link).toBeVisible({ timeout: 15_000 });
  await expect(page.locator("iframe")).toHaveCount(0);
  await link.click();
  await expect(page.getByLabel("What do you need?")).toBeVisible();
});

test("the height is taken from the form's own frame only", async ({ page, baseURL }) => {
  const { form } = await madeWith(page, "Contact us", [NEED], "ana", { sites: [siteOf(baseURL!)] });
  await openSite(page, baseURL!, form.id);
  const before = await page.locator("iframe").evaluate((f: HTMLIFrameElement) => f.style.height);
  await page.evaluate(async (id) => {
    postMessage({ ctoupForm: id, height: 9999, title: "Fake" }, "*");
    const other = document.createElement("iframe");
    other.sandbox.add("allow-scripts");
    other.srcdoc = `<script>parent.postMessage({ ctoupForm: ${JSON.stringify(id)}, height: 9999, title: "Fake" }, "*")</script>`;
    const heard = new Promise((ok) => addEventListener("message", (e) => e.source === other.contentWindow && ok(0)));
    document.body.append(other);
    await heard;
  }, form.id);
  expect(await page.locator("iframe").first().evaluate((f: HTMLIFrameElement) => f.style.height)).toBe(before);
  await expect(page.locator("iframe").first()).not.toHaveAttribute("title", "Fake");
});

test("a member finds a form, answers it in Office, and the card says who", async ({ page, context }) => {
  await page.setViewportSize(PHONE);
  const { form } = await madeWith(page, "Order a tool", [NEED], "ana", { audience: "members" });
  const colleague = await context.newPage();
  await colleague.setViewportSize(PHONE);
  const forms = await openForms(colleague, { person: "ben", team: "team-2" });
  await forms.getByRole("option", { name: "Order a tool" }).first().click();
  await expect(forms.getByText("You answer as Ben Okafor.")).toBeVisible();
  await expect(forms.getByRole("button", { name: en.editForm })).toHaveCount(0);
  expect(await violationsIn(colleague)).toEqual([]);
  await forms.getByRole("button", { name: "Send" }).click();
  await expect(forms.getByText("Answer this question.")).toBeVisible();
  await forms.getByLabel("What do you need?").fill("A drill for ben");
  expect(await colleague.evaluate(() => window.unsaved)).toBe(true);
  await forms.getByRole("button", { name: "Send" }).click();
  await expect(forms.getByRole("heading", { name: "Your answers are sent" })).toBeVisible();
  expect(await colleague.evaluate(() => window.unsaved)).toBe(false);
  await expect.poll(async () => (await cards(page)).find((c) => c.text.includes("A drill for ben"))?.who).toEqual(["ben"]);

  await page.goto(`/go/forms/${form.id}`);
  await expect(page.getByRole("heading", { name: "This form is for members" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Open it in Office" })).toHaveAttribute("href", new RegExp(`/x/ctoup_forms/forms/answer/${form.id}$`));
  await expect(page.getByText("Order a tool")).toHaveCount(0);
  expect(await violations(page)).toEqual([]);
});

test("a form that turns to members keeps what a stranger typed", async ({ page }) => {
  const { form, address } = await madeWith(page, "Order", [NEED]);
  await page.goto(address);
  await page.getByLabel("What do you need?").fill("A tree");
  await page.request.post("/run", { data: { person: "ana", command: "ctoup_forms_save", input: { change: JSON.stringify({ id: form.id, audience: "members" }) } } });
  await page.getByRole("button", { name: "Send" }).click();
  await expect(page.getByRole("alert")).toContainText("This form is for members");
  await expect(page.getByLabel("What do you need?")).toHaveValue("A tree");
});

for (const [width, dark, locale] of [[390, false, "en"], [390, true, "fr"], [1280, true, "en"], [1280, false, "fr"]] as const)
  test(`who answers is for everybody to choose, ${width} ${dark ? "dark" : "light"} ${locale}`, async ({ page, browser, baseURL }) => {
    const w = locale === "fr" ? fr : en;
    const person = locale === "fr" ? "zoe" : "ana";
    const shot = (name: string) => test.info().outputPath(`${name}-${width}-${dark ? "dark" : "light"}-${locale}.png`);
    const { form } = await madeWith(page, "Ask for a day off", [NEED, { id: "why", kind: "choice", label: "Why?", choices: [{ key: "a", label: "Rest" }, { key: "b", label: "Family" }] }], person);
    const context = await browser.newContext({ baseURL, locale, colorScheme: dark ? "dark" : "light", viewport: { width, height: 844 }, ignoreHTTPSErrors: true, reducedMotion: "reduce" });
    const office = await context.newPage();
    const forms = await openForms(office, { person, locale, dark, path: `${form.id}/settings` });

    await forms.getByLabel(w.site).fill(`${siteOf(baseURL!)}/contact`);
    await forms.getByRole("button", { name: w.addSite, exact: true }).click();
    await expect(forms.getByLabel(w.siteCode)).toHaveValue(new RegExp(`/go/forms/embed" data-form="${form.id}"`));
    await forms.getByRole("button", { name: w.copyCode }).click();
    await expect(forms.getByText(w.codeCopied)).toBeVisible();
    expect(await violationsIn(office)).toEqual([]);
    await expect(forms.getByText(w.saved, { exact: true })).toBeVisible({ timeout: 15_000 });
    await office.screenshot({ path: shot("website"), fullPage: true });
    await forms.locator("#website").scrollIntoViewIfNeeded();
    await office.screenshot({ path: shot("website-below") });

    const visitor = await context.newPage();
    await openSite(visitor, baseURL!, form.id, `&lang=${locale}`);
    await visitor.screenshot({ path: shot("site"), fullPage: true });
    const ground = () => visitor.frames()[1].evaluate(() => getComputedStyle(document.body).backgroundColor);
    expect(await ground()).toBe("rgb(255, 255, 255)");
    if (dark) {
      await openSite(visitor, baseURL!, form.id, `&lang=${locale}&scheme=light+dark`);
      await expect.poll(ground).toBe("rgb(28, 34, 43)");
      await visitor.screenshot({ path: shot("site-dark"), fullPage: true });
    }

    await forms.getByLabel(w.audiences.teams).check();
    await forms.getByLabel("Sales").check();
    await forms.getByLabel(w.anonymous, { exact: false }).last().check();
    await expect(forms.getByLabel(w.toCards)).toBeDisabled();
    expect(await violationsIn(office)).toEqual([]);
    await forms.getByText(w.audience, { exact: true }).scrollIntoViewIfNeeded();
    await office.screenshot({ path: shot("audience") });
    await expect(forms.getByText(w.saved, { exact: true })).toBeVisible({ timeout: 15_000 });

    await forms.getByRole("button", { name: w.answersOf }).click();
    await expect(forms.getByText(w.fewAnswersMore)).toBeVisible();
    expect(await violationsIn(office)).toEqual([]);

    const member = await context.newPage();
    const page2 = await openForms(member, { person, locale, dark, path: `answer/${form.id}` });
    await expect(page2.getByText(locale === "fr" ? "Ce formulaire est anonyme." : "This form is anonymous.")).toBeVisible();
    expect(await violationsIn(member)).toEqual([]);
    await member.screenshot({ path: shot("answer") });

    const list = await context.newPage();
    const all = await openForms(list, { person, locale, dark });
    await expect(all.getByRole("heading", { name: w.toAnswer })).toBeVisible();
    expect(await violationsIn(list)).toEqual([]);
    await list.screenshot({ path: shot("list") });
    await context.close();
  });
