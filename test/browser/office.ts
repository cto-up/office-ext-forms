/** What Office does for a page of an extension, for a page of tests. */
import { appSrcdoc } from "office-ext-sdk/frame";

type Request = { v: 1; id: number; method: string; params?: any };

declare global {
  interface Window {
    BUNDLE: string;
    LOCALE: string;
    PATH: string;
    /** With whom the conversation is where /form was typed. */
    CHAT?: { kind: string; id: string; name: string };
    /** What was sent to people, and whether the next pick is given up. */
    sent: unknown[];
    picksNobody: boolean;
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
    /** The card of a panel; none for the page Forms. */
    CARD: string;
    /** A panel in a meeting, and what it shared. */
    MEETING: string;
    GUEST: boolean;
    shared: unknown[];
    signal(): void;
    panel(card: string, ops?: unknown[]): Promise<{ version: number; elements: object }>;
    /** Has the panel show what is on the card now. */
    look(): Promise<void>;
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
window.sent = [];
window.runs = [];
window.refusal = undefined;
window.unsaved = false;
const frame = document.querySelector("iframe")!;
window.refresh = () =>
  frame.contentWindow!.postMessage({ v: 1, event: "refresh", data: {} }, "*");

window.look = async () => {
  const data = { ...(await window.panel(window.CARD)), canEdit: true };
  frame.contentWindow!.postMessage({ v: 1, event: "state", data }, "*");
};

window.shared = [];
/** Somebody else in the meeting changed the shared state. */
window.signal = () =>
  frame.contentWindow!.postMessage({ v: 1, event: "state", data: { version: 1, canEdit: true, elements: {} } }, "*");

async function answer({ method, params }: Request): Promise<unknown> {
  switch (method) {
    case "apply":
      if (window.MEETING) return { version: window.shared.push(params.ops) };
      return window.panel(window.CARD, params.ops);
    case "connect":
      if (window.CARD)
        return {
          app: { key: "ctoup_forms_request", name: "Request", version: "1.0.0", permissions: ["state"] },
          stateId: "s1",
          me: { userId: "ana", name: "Ana", color: "#336699" },
          locale: window.LOCALE,
          theme: { dark: window.IS_DARK, vars: window.VARS },
          guest: false,
          surface: "card_panel",
          full: false,
          canEdit: true,
          ...(await window.panel(window.CARD)),
        };
      if (window.MEETING)
        return {
          app: { key: "ctoup_forms_meeting", name: "Form", version: "1.0.0", permissions: ["state", "run"] },
          stateId: "s2",
          me: { userId: "ana", name: "Ana", color: "#336699" },
          locale: window.LOCALE,
          theme: { dark: window.IS_DARK, vars: window.VARS },
          guest: window.GUEST,
          surface: "meeting_panel",
          full: false,
          canEdit: true,
          version: 0,
          elements: {},
        };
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
        chat: window.CHAT && { id: "c1", kind: "direct", name: window.CHAT.name, to: window.CHAT },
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
    case "pickPeople":
      if (window.picksNobody) {
        window.picksNobody = false;
        throw { code: "cancelled", message: "Nobody was chosen." };
      }
      return [
        { kind: "person", id: "ben", name: "Ben Okafor" },
        { kind: "team", id: "t2", name: "Sales" },
      ];
    case "send":
      window.sent.push(params);
      return { id: "s1" };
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
