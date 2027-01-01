import { build } from "esbuild";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import type { Page } from "@playwright/test";

const at = (path: string) => fileURLToPath(new URL(path, import.meta.url));

const VARS = {
  background: "0 0% 100%",
  foreground: "222 40% 12%",
  card: "0 0% 100%",
  popover: "0 0% 100%",
  "popover-foreground": "222 40% 12%",
  muted: "215 30% 96%",
  "muted-foreground": "215 16% 40%",
  accent: "215 30% 94%",
  "accent-foreground": "222 40% 12%",
  primary: "222 70% 42%",
  "primary-foreground": "0 0% 100%",
  destructive: "0 72% 42%",
  "destructive-foreground": "0 0% 100%",
  error: "0 72% 40%",
  border: "215 20% 86%",
  input: "215 16% 58%",
  ring: "222 70% 42%",
};
const DARK = {
  ...VARS,
  background: "222 30% 9%",
  foreground: "215 25% 92%",
  card: "222 26% 12%",
  popover: "222 26% 14%",
  "popover-foreground": "215 25% 92%",
  muted: "222 22% 16%",
  "muted-foreground": "215 16% 70%",
  accent: "222 22% 20%",
  "accent-foreground": "215 25% 92%",
  primary: "217 90% 72%",
  "primary-foreground": "222 47% 11%",
  destructive: "0 85% 72%",
  "destructive-foreground": "222 47% 11%",
  error: "0 85% 75%",
  border: "222 18% 26%",
  input: "222 14% 46%",
  ring: "217 90% 72%",
};

/** Opens the page Forms in a frame as Office's, on the service of the tests. */
export async function openForms(page: Page, { person = "ana", locale = "en", path = "", dark = false, card = "", team = "", meeting = "", chat = undefined as Window["CHAT"] } = {}) {
  await page.exposeFunction("panel", async (card: string, ops?: unknown[]) =>
    (await page.request.post("/panel", { data: { person, card, ops: ops ?? [] } })).json()
  );
  await page.exposeFunction("ask", async (command: string, input: unknown) => {
    const res = await page.request.post("/run", {
      data: { person, team, meeting, command, input: input ?? {} },
    });
    return res.json();
  });
  await page.exposeFunction("pick", async (file: { name: string; data: string }) =>
    (await page.request.post("/pick", { data: { person, ...file } })).json()
  );
  const js = await build({
    entryPoints: [at("office.ts")],
    bundle: true,
    write: false,
    format: "iife",
    target: "es2022",
  });
  const values = {
    BUNDLE: readFileSync(at(`../../apps/${card ? "ctoup_forms_request" : meeting ? "ctoup_forms_meeting" : "ctoup_forms_page"}/index.html`), "utf8"),
    LOCALE: locale,
    PATH: path,
    CHAT: chat,
    CARD: card,
    MEETING: meeting,
    GUEST: person.startsWith("guest-"),
    IS_DARK: dark,
    VARS: dark ? DARK : VARS,
  };
  await page.setContent(`<!doctype html><title>office</title><meta name="viewport" content="width=device-width"><body style="margin:0">
<iframe sandbox="allow-scripts" allow="fullscreen" title="Forms" style="display:block;width:100vw;height:100vh;border:0"></iframe>
<script>Object.assign(window, ${JSON.stringify(values).replace(/</g, "\\u003c")});</script>
<script>${js.outputFiles[0].text.replace(/<\/script/g, "<\\/script")}</script>`);
  return page.frameLocator("iframe").frameLocator("iframe");
}
