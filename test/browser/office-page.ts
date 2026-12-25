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
/** Opens the page Forms in a frame as Office's, on the service of the tests. */
export async function openForms(page: Page, { person = "ana", locale = "en", path = "" } = {}) {
  await page.exposeFunction("ask", async (command: string, input: unknown) => {
    const res = await page.request.post("/run", {
      data: { person, command, input: input ?? {} },
    });
    return res.json();
  });
  const js = await build({
    entryPoints: [at("office.ts")],
    bundle: true,
    write: false,
    format: "iife",
    target: "es2022",
  });
  const values = {
    BUNDLE: readFileSync(at("../../apps/ctoup_forms_page/index.html"), "utf8"),
    LOCALE: locale,
    PATH: path,
    VARS,
  };
  await page.setContent(`<!doctype html><title>office</title><body style="margin:0">
<iframe sandbox="allow-scripts" allow="fullscreen" title="Forms" style="display:block;width:100vw;height:100vh;border:0"></iframe>
<script>Object.assign(window, ${JSON.stringify(values).replace(/</g, "\\u003c")});</script>
<script>${js.outputFiles[0].text.replace(/<\/script/g, "<\\/script")}</script>`);
  return page.frameLocator("iframe");
}
