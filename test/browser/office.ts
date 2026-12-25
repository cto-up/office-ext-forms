/** What Office does for a page of an extension, for a page of tests. */
import { appSrcdoc } from "office-app-sdk/frame";

type Request = { v: 1; id: number; method: string; params?: any };

declare global {
  interface Window {
    BUNDLE: string;
    LOCALE: string;
    PATH: string;
    VARS: Record<string, string>;
    paths: string[];
    links: string[];
    unsaved: boolean;
    ask(
      command: string,
      input: unknown
    ): Promise<{ status: string; sentence: string; data: unknown }>;
  }
}

window.paths = [];
window.links = [];
window.unsaved = false;
const frame = document.querySelector("iframe")!;

async function answer({ method, params }: Request): Promise<unknown> {
  switch (method) {
    case "connect":
      return {
        app: { key: "ctoup_forms_page", name: "Forms", version: "1.0.0", permissions: ["state"] },
        stateId: "",
        me: { userId: "ana", name: "Ana", color: "#336699" },
        locale: window.LOCALE,
        theme: { dark: false, vars: window.VARS },
        guest: false,
        surface: "full_page",
        full: false,
        version: 0,
        canEdit: true,
        elements: {},
        page: { key: "forms", path: window.PATH },
      };
    case "run": {
      const run = await window.ask(params.command, params.input);
      if (run.status !== "done")
        throw { code: "command_failed", message: run.sentence };
      return run.data;
    }
    case "navigate":
      window.paths.push(params.path);
      return true;
    case "openLink":
      window.links.push(params.url);
      return true;
    case "unsaved":
      window.unsaved = params.on;
      return true;
    default:
      return true;
  }
}

window.addEventListener("message", (e) => {
  const request = e.data as Request;
  if (e.source !== frame.contentWindow || request?.v !== 1 || !request.method)
    return;
  const reply = (more: object) =>
    frame.contentWindow!.postMessage({ v: 1, id: request.id, ...more }, "*");
  answer(request).then(
    (result) => reply({ result }),
    ({ code, message }) => reply({ error: { code, message } })
  );
});
frame.srcdoc = appSrcdoc(window.BUNDLE);
