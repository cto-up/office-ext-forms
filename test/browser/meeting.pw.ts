import { expect, test } from "@playwright/test";
import { wordsIn } from "../../panel/meeting/words";
import { madeWith, violationsIn } from "./help";
import { openForms } from "./office-page";

const QUESTIONS = [
  { id: "how", kind: "scale", label: "How was it?", min: 1, max: 5, required: true },
  { id: "keep", kind: "choice", label: "What do we keep?", choices: [{ key: "a", label: "The demo" }, { key: "b", label: "The quiz" }] },
  { id: "why", kind: "long", label: "Anything else?" },
];
const TEAM = "team-1";

for (const [width, dark, locale] of [[390, false, "en"], [390, true, "fr"], [1280, true, "en"], [1280, false, "fr"]] as const)
  test(`everyone answers a form in a meeting, then reads the results, ${width} ${dark ? "dark" : "light"} ${locale}`, async ({ page, context }) => {
    const w = wordsIn(locale);
    const shot = (name: string) => test.info().outputPath(`${name}-${width}-${dark ? "dark" : "light"}-${locale}.png`);
    const meeting = `meeting-${test.info().testId}`;
    const person = locale === "fr" ? "zoe" : "ana";
    const title = `Retro ${test.info().testId}`;
    await madeWith(page, title, QUESTIONS, person, { destination: "answers" });
    // A panel is narrow beside a call, and as wide as a phone on one.
    const size = { width: Math.min(width, 420), height: 844 };
    const [hostPage, guestPage] = [await context.newPage(), await context.newPage()];
    for (const p of [hostPage, guestPage]) await p.setViewportSize(size);
    const host = await openForms(hostPage, { person, locale, dark, meeting, team: TEAM });
    const guest = await openForms(guestPage, { person: locale === "fr" ? "guest-luc" : "guest-dan", locale, dark, meeting });
    await expect(guest.getByText(w.waiting)).toBeVisible();
    await expect(host.getByRole("heading", { name: w.pick })).toBeVisible();
    expect(await violationsIn(hostPage)).toEqual([]);
    await hostPage.screenshot({ path: shot("pick") });

    await host.getByRole("option", { name: title }).click();
    await expect(host.getByRole("heading", { name: w.yours })).toBeVisible();
    expect(await hostPage.evaluate(() => JSON.stringify(window.shared))).not.toContain(title);
    await guestPage.evaluate(() => window.signal());
    await guest.getByLabel("4", { exact: true }).check();
    await guest.getByLabel("The quiz").check();
    // Something else changes while they type.
    await guestPage.evaluate(() => window.signal());
    await guest.getByLabel("Anything else?").fill("More of it");
    await expect(guest.getByLabel("The quiz")).toBeChecked();
    await guest.locator("input[name=email]").fill("dan@example.com");
    expect(await violationsIn(guestPage)).toEqual([]);
    await guestPage.screenshot({ path: shot("fill") });
    await guest.locator("[data-send]").click();
    await expect(guest.locator("h1", { hasText: locale === "fr" ? "Vos réponses sont envoyées" : "Your answers are sent" })).toBeVisible();
    await expect(guest.getByRole("button", { name: w.show })).toHaveCount(0);
    await expect(guest.getByText(w.results)).toHaveCount(0);

    await host.getByRole("button", { name: w.show }).click();
    await expect(host.getByText("More of it")).toBeVisible();
    await expect(guest.getByText("More of it")).toHaveCount(0);
    await guestPage.evaluate(() => window.signal());
    await expect(guest.getByText("More of it")).toBeVisible();
    await expect(guest.getByText("dan@example.com")).toHaveCount(0);
    expect(await violationsIn(hostPage)).toEqual([]);
    expect(await violationsIn(guestPage)).toEqual([]);
    await hostPage.screenshot({ path: shot("results") });

    await host.getByRole("button", { name: w.end }).click();
    await expect(host.getByRole("heading", { name: w.pick })).toBeVisible();
    await guestPage.evaluate(() => window.signal());
    await expect(guest.getByText(w.waiting)).toBeVisible();
  });
