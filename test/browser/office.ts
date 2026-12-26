/** What Office does for a page of an extension, for a page of tests. */
import { appSrcdoc } from "office-app-sdk/frame";

type Request = { v: 1; id: number; method: string; params?: any };

declare global {
  interface Window {
    BUNDLE: string;
    LOCALE: string;
    PATH: string;
    IS_DARK: boolean;
    VARS: Record<string, string>;
    /** What Office says to the next changes, in place of asking the service. */
    refusal: { code: string; message: string } | undefined;
    runs: string[];
    refresh(): void;
    /** What the person picks next, as Office gives it. */
    picks: { name: string; data: string }[];
    files: string[];
    pick(file: { name: string; data: string }): Promise<unknown>;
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
window.picks = [];
window.files = [];
window.links = [];
window.runs = [];
window.refusal = undefined;
window.unsaved = false;
const frame = document.querySelector("iframe")!;
window.refresh = () =>
  frame.contentWindow!.postMessage({ v: 1, event: "refresh", data: {} }, "*");

async function answer({ method, params }: Request): Promise<unknown> {
  switch (method) {
    case "connect":
      return {
        app: { key: "ctoup_forms_page", name: "Forms", version: "1.0.0", permissions: ["state"] },
        stateId: "",
        me: { userId: "ana", name: "Ana", color: "#336699" },
        locale: window.LOCALE,
        theme: { dark: window.IS_DARK, vars: window.VARS },
        guest: false,
        surface: "full_page",
        full: false,
        version: 0,
        canEdit: true,
        elements: {},
        page: { key: "forms", path: window.PATH },
      };
    case "run": {
      window.runs.push(params.command);
      if (window.refusal && params.command === "ctoup_forms_save")
        throw window.refusal;
      const run = await window.ask(params.command, params.input);
      if (run.status !== "done")
        throw { code: "command_failed", message: run.sentence };
      return run.data;
    }
    case "navigate":
      window.paths.push(params.path);
      return true;
    case "pickFiles":
      return Promise.all(window.picks.map((f) => window.pick(f)));
    case "saveFile":
      window.files.push(params.id);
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
