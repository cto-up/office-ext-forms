import { expect, test, type Page } from "@playwright/test";
import { email, cards, madeWith, violations, PHONE } from "./help";
import { openForms } from "./office-page";

const YES_NO = [
  { key: "yes", label: "Yes" },
  { key: "no", label: "No" },
];
const urgent = [
  { id: "need", kind: "short", label: "What do you need?", required: true },
  { id: "urgent", kind: "choice", label: "Is it urgent?", choices: YES_NO, required: true },
  { id: "bywhen", kind: "date", label: "By when?", required: true, show: { rules: [{ question: "urgent", op: "is", value: "yes" }] } },
];
const plan = (max = 2) => ({ id: "plan", kind: "file", label: "Your plans", max, accept: ["image", "pdf"] });
const PDF = Buffer.from("%PDF-1.7\nA plan");
const file = (name: string, buffer = PDF, mimeType = "application/pdf") => ({ name, buffer, mimeType });

const send = (page: Page) => page.getByRole("button", { name: "Send" }).click();
const sent = (page: Page) => expect(page.getByRole("heading", { name: "Your answers are sent" })).toBeFocused();
const cardOf = (page: Page, from: string) => async () => (await cards(page)).find((c) => c.from === from);
/** The same form where the page has the origin of its address. */
const stored = async (page: Page, address: string) => {
  const res = await page.request.get(address, { maxRedirects: 0 });
  return res.headers()["location"].replace("/public/", "/stored/").replace(/^\/stored\/[^/]+/, "/stored");
};

test.beforeEach(({ page }) => page.setViewportSize(PHONE));

test("a question that is not asked is not required, and not kept", async ({ page }) => {
  const { address } = await madeWith(page, "Order", urgent);
  await page.goto(address);
  const when = page.getByLabel("By when?");
  await expect(when).toBeHidden();
  await page.getByLabel("Yes").focus();
  await page.keyboard.press("Space");
  await expect(when).toBeVisible();
  expect(await violations(page)).toEqual([]);
  await send(page);
  await expect(page.getByRole("alert")).toContainText("3 answers need a correction");
  await expect(when).toBeVisible();
  await when.fill("2027-03-31");
  await page.getByLabel("No", { exact: true }).check();
  await expect(when).toBeHidden();
  await page.getByLabel("What do you need?").fill("A tree");
  const mine = email();
  await page.getByLabel("Your email address").fill(mine);
  await send(page);
  await sent(page);
  await expect.poll(async () => (await cardOf(page, mine)())?.text).toContain("Is it urgent?\n> No");
  expect((await cardOf(page, mine)())!.text).not.toContain("By when");
});

test("the browser and the service agree on what is asked", async ({ page }) => {
  const list = [{ key: "a", label: "A" }, { key: "b", label: "B" }];
  const rule = (question: string, op: string, value = "") => ({ rules: [{ question, op, value }] });
  const { address } = await madeWith(page, "Conditions", [
    { id: "text", kind: "short", label: "Text" },
    { id: "many", kind: "choices", label: "Many", choices: list },
    { id: "rank", kind: "ranking", label: "Rank", choices: list },
    { id: "s1", kind: "short", label: "Text has tree", required: true, show: rule("text", "contains", " TREE") },
    { id: "s2", kind: "short", label: "Text is not tree", required: true, show: rule("text", "is_not", "tree") },
    { id: "s3", kind: "short", label: "Many has B", required: true, show: rule("many", "is", "b") },
    { id: "s4", kind: "short", label: "No rank", required: true, show: rule("rank", "empty") },
    { id: "s5", kind: "short", label: "All", required: true, show: { rules: [rule("text", "contains", "tree").rules[0], rule("many", "empty").rules[0]] } },
    { id: "s6", kind: "short", label: "Any", required: true, show: { any: true, rules: [rule("text", "is", "tree").rules[0], rule("many", "empty").rules[0]] } },
    { id: "s7", kind: "short", label: "After a hidden one", required: true, show: rule("s1", "empty") },
  ]);
  await page.goto(address);
  const asked = () => page.locator("[data-show]:visible").evaluateAll((all) => all.map((e) => (e as HTMLElement).dataset.question));
  const wrong = () => page.locator(".wrong").evaluateAll((all) => all.map((e) => (e as HTMLElement).dataset.question).filter((q) => q !== "email"));
  const steps: [() => Promise<unknown>, string[]][] = [
    [async () => {}, ["s2", "s4", "s6", "s7"]],
    [() => page.getByLabel("Text", { exact: false }).first().fill("Tree"), ["s1", "s4", "s5", "s6", "s7"]],
    [() => page.getByLabel("B", { exact: true }).first().check(), ["s1", "s3", "s4", "s6", "s7"]],
    [() => page.getByRole("combobox", { name: "Place: A" }).selectOption("1"), ["s1", "s3", "s6", "s7"]],
  ];
  for (const [act, want] of steps) {
    await act();
    const names = want.map((s) => `q-${s}`);
    expect(await asked()).toEqual(names);
    await send(page);
    await expect(page.locator("[data-sent]")).toBeEmpty();
    await expect.poll(async () => (await wrong()).filter((q) => q !== "q-rank")).toEqual(names);
  }
});

test("a page closed halfway has its answers when it is opened again", async ({ page, context }) => {
  const { address } = await madeWith(page, "Order", [...urgent, plan()]);
  const at = await stored(page, address);
  await page.goto(at);
  await expect(page.getByText("your answers stay in this browser only, for 30 days")).toBeVisible();
  await page.getByLabel("What do you need?").fill("A tree");
  await page.getByLabel("Yes").check();
  await page.getByLabel("By when?").fill("2027-03-31");
  await page.close();

  const again = await context.newPage();
  await again.setViewportSize(PHONE);
  await again.goto(at);
  await expect(again.getByText("Your answers from last time are here.")).toBeVisible();
  await expect(again.getByLabel("What do you need?")).toHaveValue("A tree");
  await expect(again.getByLabel("By when?")).toHaveValue("2027-03-31");
  expect(await violations(again)).toEqual([]);
  await again.getByRole("button", { name: "Start again" }).click();
  await expect(again.getByLabel("What do you need?")).toHaveValue("");
  await expect(again.getByLabel("By when?")).toBeHidden();
  await again.getByRole("button", { name: "Bring my answers back" }).click();
  await expect(again.getByLabel("By when?")).toHaveValue("2027-03-31");
  await again.getByLabel("Your email address").fill(email());
  await send(again);
  await sent(again);
  await again.goto(at);
  await expect(again.getByLabel("What do you need?")).toHaveValue("");
  await expect(again.getByRole("button", { name: "Start again" })).toBeHidden();
});

test("answers are kept for 30 days, and no longer", async ({ page }) => {
  const { address } = await madeWith(page, "Order", urgent);
  const at = await stored(page, address);
  const old = async (days: number) => {
    await page.goto(at);
    await page.evaluate(([path, days]) => {
      localStorage.setItem(`form ${path}`, JSON.stringify({ at: Date.now() - Number(days) * 864e5, typed: [["q-need", "Old"]] }));
      localStorage.setItem("form /another", JSON.stringify({ at: 0, typed: [] }));
    }, [at, days]);
    await page.reload();
  };
  await old(29.9);
  await expect(page.getByLabel("What do you need?")).toHaveValue("Old");
  await old(30.1);
  await expect(page.getByLabel("What do you need?")).toHaveValue("");
  expect(await page.evaluate(() => localStorage.length)).toBe(0);
});

test("without storage, the page promises nothing, and Safari keeps answers through a reload", async ({ page, browserName }) => {
  const { address } = await madeWith(page, "Order", urgent);
  await page.goto(address);
  await page.getByLabel("What do you need?").fill("A tree");
  await page.getByLabel("Yes").check();
  await expect(page.locator("[data-kept]")).toBeHidden();
  if (browserName !== "webkit") return;
  await expect.poll(() => page.evaluate(() => JSON.stringify(history.state))).toContain("A tree");
  await page.reload();
  await expect(page.getByLabel("What do you need?")).toHaveValue("A tree");
  await expect(page.getByLabel("By when?")).toBeVisible();
});

test("a file that is too large is said beside it when it is picked, and the answers stay", async ({ page }) => {
  const { address } = await madeWith(page, "Order", [urgent[0], plan()]);
  let posts = 0;
  page.on("request", (r) => r.method() === "POST" && r.url().includes("/public/") && posts++);
  await page.goto(address);
  await page.getByLabel("What do you need?").fill("A tree");
  const mine = email();
  await page.getByLabel("Your email address").fill(mine);
  const input = page.getByLabel("Your plans");
  const box = input.locator("..");
  await input.setInputFiles(file("film.pdf", Buffer.alloc(30 << 20, "x")));
  await expect(box).toContainText("“film.pdf” is 30 MB; the limit is 25 MB. Give a smaller one.");
  await expect(input).toHaveAccessibleDescription(/is 30 MB; the limit is 25 MB/);
  await send(page);
  await expect(input).toBeFocused();
  expect(posts).toBe(0);
  expect(await violations(page)).toEqual([]);
  await expect(page.getByLabel("What do you need?")).toHaveValue("A tree");
  await page.getByRole("button", { name: "Remove film.pdf" }).click();
  await expect(input).toBeFocused();

  await input.setInputFiles(file("song.mp3", PDF, "audio/mpeg"));
  await expect(box).toContainText("“song.mp3” is not of a kind this form takes. It takes images, PDF.");
  await page.getByRole("button", { name: "Remove song.mp3" }).click();
  for (const name of ["a.pdf", "b.pdf", "c.pdf"]) await input.setInputFiles(file(name));
  await expect(box).toContainText("You gave 3 files; the limit is 2. Remove 1.");
  await page.getByRole("button", { name: "Remove b.pdf" }).click();

  // A program with the name of a PDF: only the service opens it. Nothing else is lost.
  await page.getByRole("button", { name: "Remove a.pdf" }).click();
  await input.setInputFiles(file("a.pdf", Buffer.from("MZ\x90\x00\x03", "latin1")));
  await send(page);
  await expect(page.getByRole("alert")).toContainText("one answer needs a correction");
  await expect(page.getByLabel("Your plans")).toBeFocused();
  await expect(page.locator(".wrong")).toContainText("“a.pdf” is not of a kind this form takes");
  await expect(page.getByText("Pick your files again")).toBeHidden();
  await page.getByRole("button", { name: "Remove a.pdf" }).click();
  await send(page);
  await sent(page);
  await expect.poll(async () => (await cardOf(page, mine)())?.files).toEqual(["c.pdf"]);
});

test("what is wrong is said beside its question, and a file is not to pick again", async ({ page }) => {
  const { address } = await madeWith(page, "Order", [plan(), urgent[0], { id: "how", kind: "number", label: "How many?", max: 5 }]);
  await page.goto(address);
  await page.getByLabel("Your plans").setInputFiles([file("a.pdf"), file("b.pdf")]);
  await page.getByLabel("How many?").fill("6");
  await page.getByLabel("Your email address").fill("lea@");
  await send(page);
  await expect(page.getByLabel("What do you need?")).toBeFocused();
  await expect(page.getByLabel("What do you need?")).toHaveAccessibleDescription(/Answer this question/);
  await expect(page.getByLabel("How many?")).toHaveAccessibleDescription(/Type a number of 5 or less/);
  await expect(page.getByLabel("How many?")).toHaveValue("6");
  await expect(page.getByLabel("Your email address")).toHaveAccessibleDescription(/Type a full email address/);
  await expect(page).toHaveTitle(/^To correct/);
  await page.getByLabel("What do you need?").fill("A tree");
  await page.getByLabel("How many?").fill("5");
  const mine = email();
  await page.getByLabel("Your email address").fill(mine);
  await send(page);
  await sent(page);
  await expect(page).toHaveTitle(/^Your answers are sent/);
  await expect.poll(async () => (await cardOf(page, mine)())?.files).toEqual(["a.pdf", "b.pdf"]);
  await page.getByRole("link", { name: "Send another answer" }).click();
  await expect(page.getByLabel("What do you need?")).toHaveValue("");
});

test("a server that does not answer loses nothing", async ({ page }) => {
  const { address } = await madeWith(page, "Order", [urgent[0], plan()]);
  await page.goto(address);
  await page.getByLabel("What do you need?").fill("A tree");
  await page.getByLabel("Your plans").setInputFiles(file("a.pdf"));
  const mine = email();
  await page.getByLabel("Your email address").fill(mine);
  // As the web server before the service refuses a body it finds too large.
  await page.route("**/public/**", (r) => (r.request().method() === "POST" ? r.fulfill({ status: 413, body: "<h1>413</h1>" }) : r.continue()));
  await send(page);
  await expect(page.getByRole("alert")).toContainText("this page did not reach the form");
  await page.unroute("**/public/**");
  await expect(page.getByLabel("What do you need?")).toHaveValue("A tree");
  await send(page);
  await sent(page);
  await expect.poll(async () => (await cardOf(page, mine)())?.files).toEqual(["a.pdf"]);
});

test("without scripts, a form is answered and corrected", async ({ browser, baseURL, page }) => {
  const { address } = await madeWith(page, "Order", [...urgent, plan()]);
  const context = await browser.newContext({ baseURL, javaScriptEnabled: false, locale: "en" });
  const plain = await context.newPage();
  await plain.goto(address);
  await plain.getByLabel("What do you need?").fill("A tree");
  await plain.getByLabel("Your plans").setInputFiles(file("a.pdf"));
  await plain.getByLabel("No", { exact: true }).check();
  await send(plain);
  await expect(plain.getByText("Pick your files again")).toBeVisible();
  await expect(plain.getByLabel("What do you need?")).toHaveValue("A tree");
  const mine = email();
  await plain.getByLabel("Your email address").fill(mine);
  // Again, if it went faster than a person.
  await expect(async () => {
    await plain.getByLabel("Your plans").setInputFiles(file("a.pdf"));
    await send(plain);
    await expect(plain.getByRole("heading", { name: "Your answers are sent" })).toBeVisible({ timeout: 1000 });
  }).toPass();
  await context.close();
  await expect.poll(async () => (await cardOf(page, mine)())?.files).toEqual(["a.pdf"]);
});

test("a form with everything is light, and there in two seconds on a slow phone", async ({ page, browserName }) => {
  test.skip(browserName !== "chromium", "only Chromium can slow the network of a test");
  const { address } = await madeWith(page, "Order", [...urgent, plan(), ...Array.from({ length: 30 }, (_, i) => ({ id: `q${i}`, kind: "choices", label: `Question ${i}`, choices: YES_NO }))]);
  const tools = await page.context().newCDPSession(page);
  await tools.send("Network.enable");
  let bytes = 0;
  tools.on("Network.loadingFinished", (e) => (bytes += e.encodedDataLength));
  await tools.send("Network.emulateNetworkConditions", { offline: false, latency: 150, downloadThroughput: 1.6e6 / 8, uploadThroughput: 750e3 / 8 });
  await tools.send("Emulation.setCPUThrottlingRate", { rate: 4 });
  const begun = Date.now();
  await page.goto(address);
  await page.getByLabel("What do you need?").fill("A tree");
  expect(Date.now() - begun).toBeLessThan(2000);
  expect(bytes).toBeGreaterThan(5_000);
  expect(bytes).toBeLessThan(100_000);
});

test("an author makes a condition and a question of files, and tries them", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 900 });
  const { form } = await madeWith(page, "Order", [urgent[1], { id: "bywhen", kind: "date", label: "By when?" }]);
  const app = await openForms(page, { path: form.id });
  await app.getByRole("textbox", { name: "Question", exact: true }).nth(1).focus();
  await app.getByRole("button", { name: "Ask this only when…" }).click();
  await expect(app.getByRole("combobox", { name: "Condition 1: answer" })).toHaveValue("yes");
  await app.getByRole("button", { name: "Add a question" }).click();
  await page.keyboard.type("Your photos");
  await expect(app.getByRole("combobox", { name: /Kind of answer/ })).toHaveValue("file");
  await expect(app.getByText("Asked only when “Is it urgent?” is “Yes”")).toBeVisible();
  await app.getByRole("button", { name: "Try it" }).click();
  await expect(app.getByRole("main").getByRole("textbox", { name: /By when/ })).toBeHidden();
  await app.getByLabel("Yes").check();
  await expect(app.getByRole("main").getByRole("textbox", { name: /By when/ })).toBeVisible();
  await page.evaluate((data) => (window.picks = [{ name: "plan.pdf", data }]), PDF.toString("base64"));
  await app.locator("input[type=file][name]").click();
  await expect(app.getByText("plan.pdf (0.1 MB)")).toBeVisible();
  await app.locator("[data-send]").click();
  await expect(app.getByText("Type your email address, so that")).toBeVisible();
  await expect(app.getByText("plan.pdf (0.1 MB)")).toBeVisible();
  const mine = email();
  await app.locator('input[type="email"]').fill(mine);
  await app.locator("[data-send]").click();
  await expect(app.getByText("This card is on your board")).toBeVisible();
  await expect.poll(async () => (await cardOf(page, mine)())?.files).toEqual(["plan.pdf"]);
});
