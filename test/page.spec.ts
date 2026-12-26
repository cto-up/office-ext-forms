import { flushPromises, mount } from "@vue/test-utils";
import { defineParts, OfficeButton, OfficeField, OfficeList, OfficeMenu, OfficeToast } from "office-app-sdk/parts";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import App from "../panel/src/App.vue";
import { apply, type Change } from "../panel/src/change";
import { forgetChanges } from "../panel/src/draft";
import { blank, question, type Form, type OpenForm, type Question } from "../panel/src/service";
import { en, fr } from "../panel/src/words";

defineParts(OfficeButton, OfficeField, OfficeList, OfficeMenu, OfficeToast);

// happy-dom throws here when the focus is in another shadow root.
const focused = Object.getOwnPropertyDescriptor(ShadowRoot.prototype, "activeElement")!.get!;
Object.defineProperty(ShadowRoot.prototype, "activeElement", {
  configurable: true,
  get() {
    try {
      return focused.call(this);
    } catch {
      return null;
    }
  },
});

const need = { id: "need", kind: "long", label: "Need", required: true } as Partial<Question>;

const opened = (more: Partial<OpenForm> = {}, form: object = {}) =>
  ({
    form: blank({ id: "f1", version: 1, title: "Ask", questions: [need as Question], ...form }),
    address: "https://acme.office.example/go/forms/f1",
    fields: [{ key: "budget", label: "Budget", kind: "number", choices: null }],
    org: "Acme",
    logo: "",
    counts: { answers: 0, kept: 0, waiting: 0, files: 0, refused: {} },
    limits: { title: 100, intro: 1000, thanks: 500, questions: 100, label: 200, help: 500, choices: 50, choice: 200, rows: 20, columns: 10, end: 40, scale: 10, files: 5, fileMegabytes: 25, rules: 10, ruleValue: 200, teams: 20, sites: 2, site: 200, group: 5 },
    teams: [{ id: "t1", name: "Garden" }, { id: "t2", name: "Sales" }],
    team: "t1",
    words: { optional: "optional", send: "Send", email: "Your email address", oneFile: "1 file of %s MB: %s", manyFiles: "%d files of %s MB: %s" },
    fileKinds: { image: "images", pdf: "PDF", document: "documents", sheet: "sheets", zip: "ZIP" },
    ...more,
  }) as unknown as OpenForm;

/** What the service keeps, as others and this page change it. */
let theirs: OpenForm;
let changes: Change[];
let commands: Record<string, (input: any) => unknown>;
let refresh: (() => void)[];
let page: ReturnType<typeof mount>;

const others = (change: Change) => {
  theirs.form = { ...apply(theirs.form, change), version: theirs.form.version + 1 };
};
const save = (input: { change: string }) => {
  const change: Change = JSON.parse(input.change);
  changes.push(change);
  others(change);
  theirs.form.id ||= "f1";
  return { form: theirs.form, address: theirs.address };
};

async function show(path = "f1", locale = "en") {
  const office = {
    context: { locale, page: { path }, theme: { dark: false } },
    run: vi.fn(async (key: string, input: unknown) => JSON.parse(JSON.stringify((await commands[key](input)) ?? null))),
    navigate: vi.fn(),
    onNavigate: () => () => {},
    onTheme: () => () => {},
    onRefresh: (cb: () => void) => {
      refresh.push(cb);
      return () => {};
    },
    openLink: vi.fn(async () => {}),
    setUnsaved: vi.fn(),
  };
  page = mount(App, { props: { app: office as any }, attachTo: document.body });
  await flushPromises();
  return office;
}

/** Everything on the page, the form's shadow included. */
function all<T extends HTMLElement>(css: string, root: ParentNode = document): T[] {
  return [
    ...root.querySelectorAll<T>(css),
    ...[...root.querySelectorAll("*")].flatMap((e) => (e.shadowRoot && !e.localName.includes("-") ? all<T>(css, e.shadowRoot) : [])),
  ];
}
const box = (name: string, nth = 0) => all<HTMLTextAreaElement>(`textarea[aria-label="${name}"]`)[nth];
const labels = () => all<HTMLTextAreaElement>(`textarea[aria-label="${en.question}"]`).map((b) => b.value);
const text = () => all("p, span, div, li, button, office-button").map((e) => e.textContent).join("\n");
const alerts = () => all("[role=alert]").map((e) => e.textContent).join("\n");
const wait = async (ms: number) => {
  await vi.advanceTimersByTimeAsync(ms);
  await flushPromises();
};
async function press(name: string) {
  const button = all("button, office-button").find((b) => [b.textContent?.trim(), b.getAttribute("aria-label"), b.getAttribute("label")].includes(name));
  if (!button) throw new Error(`no button ${name}`);
  button.click();
  await flushPromises();
}
async function type(el: HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement, value: string) {
  el.focus();
  el.value = value;
  el.dispatchEvent(new Event(el.localName === "select" ? "change" : "input", { bubbles: true, composed: true }));
  await flushPromises();
}

beforeEach(() => {
  vi.useFakeTimers();
  forgetChanges();
  refresh = [];
  changes = [];
  theirs = opened();
  commands = { ctoup_forms_open: () => theirs, ctoup_forms_list: () => ({ forms: [], toAnswer: [] }), ctoup_forms_save: save };
});
afterEach(() => {
  page.unmount();
  vi.useRealTimers();
});

test("what is typed is saved by itself, and what is typed meanwhile stays", async () => {
  const office = await show();
  await type(box(en.title), "First");
  expect(changes).toEqual([]);
  let done = () => {};
  commands.ctoup_forms_save = (input) => new Promise((ok) => (done = () => ok(save(input))));
  await wait(1500);
  await type(box(en.title), "First and more");
  done();
  await flushPromises();
  expect(changes).toEqual([{ id: "f1", title: "First" }]);
  expect(box(en.title).value).toBe("First and more");
  expect(office.setUnsaved).toHaveBeenLastCalledWith(true);

  commands.ctoup_forms_save = save;
  await wait(5000);
  expect(changes[1]).toEqual({ id: "f1", title: "First and more" });
  expect(text()).toContain(en.saved);
  expect(office.setUnsaved).toHaveBeenLastCalledWith(false);
});

test("a long evening of typing stays under the changes Office takes in an hour", async () => {
  await show();
  for (let i = 0; i < 1800; i++) {
    await type(box(en.title), `Title ${i}`);
    await wait(2000);
  }
  expect(changes.length).toBeGreaterThan(30);
  expect(changes.length).toBeLessThan(290);
}, 30_000);

test("a refusal is shown, and what was typed is kept until they say otherwise", async () => {
  commands.ctoup_forms_save = () => {
    throw Object.assign(new Error("The title is 101 characters; the limit is 100."), { code: "command_failed" });
  };
  await show();
  await type(box(en.title), "x".repeat(101));
  expect(text()).toContain(en.overOf(1, 100));
  await wait(1500);
  expect(alerts()).toContain("The title is 101 characters");
  expect(text()).toContain(en.notSaved);
  expect(box(en.title).value).toHaveLength(101);
  await press(en.last);
  expect(box(en.title).value).toBe("Ask");
  expect(alerts()).toBe("");
});

test("when Office takes no change for now, it is said, and saved later", async () => {
  commands.ctoup_forms_save = () => {
    throw Object.assign(new Error("Too many"), { code: "rate_limited" });
  };
  await show();
  await type(box(en.title), "Mine");
  await wait(1500);
  expect(alerts()).toContain(en.stopped);
  commands.ctoup_forms_save = save;
  await wait(60_000);
  expect(theirs.form.title).toBe("Mine");
  expect(alerts()).toBe("");
});

test("what somebody else changes comes in, and what is typed here stays", async () => {
  await show();
  await type(box(en.question), "Mine");
  others({ title: "Theirs", questions: [question({ id: "t", label: "Their question" })], order: ["t", "need"] });
  theirs.counts = { answers: 3, kept: 0, waiting: 1, files: 0, refused: { email: 2, robot: 1 } };
  refresh.forEach((cb) => cb());
  await flushPromises();
  expect(box(en.title).value).toBe("Theirs");
  expect(labels()).toEqual(["Their question", "Mine"]);
  expect(text()).toContain(en.waiting(1));
  expect(text()).toContain(en.refusedTitle(3));
  expect(text()).toContain(en.reasons.email(2));
  await wait(1500);
  expect(changes).toEqual([{ id: "f1", questions: [{ id: "need", label: "Mine" }] }]);
});

test("the kind of a new question is proposed from its words, until one is picked", async () => {
  await show();
  await press(`+ ${en.add}`);
  await type(box(en.question, 1), "What is your email?");
  const kind = () => all<HTMLSelectElement>("select.kind")[0];
  expect(kind().value).toBe("email");
  expect(text()).toContain(en.proposed);
  await type(kind(), "short");
  await type(box(en.question, 1), "What is your work email?");
  expect(kind().value).toBe("short");
  await type(kind(), "field:budget");
  await wait(1500);
  expect(theirs.form.questions[1]).toMatchObject({ kind: "field", field: "budget" });
});

test("Enter goes to the next question", async () => {
  await show();
  box(en.question).dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true, cancelable: true }));
  await flushPromises();
  expect(labels()).toEqual(["Need", ""]);
  expect((box(en.question).getRootNode() as ShadowRoot).activeElement).toBe(box(en.question, 1));
});

test("several lines pasted are several choices", async () => {
  theirs = opened({}, { questions: [question({ id: "c", kind: "choice", label: "Day", choices: [{ key: "a", label: "" }] })] });
  await show();
  box(en.question).focus();
  await flushPromises();
  const paste = Object.assign(new Event("paste", { bubbles: true, cancelable: true }), {
    clipboardData: { getData: () => "- Monday\n- Tuesday\n\nWednesday" },
  });
  box(en.choice(1)).dispatchEvent(paste);
  await wait(1500);
  expect(theirs.form.questions[0].choices.map((c) => c.label)).toEqual(["Monday", "Tuesday", "Wednesday"]);
});

test("once answers came, removing a question or changing its kind says before what it does", async () => {
  theirs = opened({ counts: { answers: 2, kept: 0, waiting: 0, files: 0, refused: {} } });
  await show();
  expect(text()).toContain(en.answered(2));
  box(en.question).focus();
  await flushPromises();
  await type(all<HTMLSelectElement>("select.kind")[0], "short");
  expect(alerts()).toContain(en.kindAnswered(2, en.kinds.short));
  await press(en.keep);
  await wait(10_000);
  expect(changes).toEqual([]);

  await press(en.remove);
  expect(labels()).toEqual(["Need"]);
  expect(alerts()).toContain(en.removeAnswered(2));
  all(".asking button")[0].click();
  await flushPromises();
  expect(labels()).toEqual([]);
  await wait(1500);
  expect(changes).toEqual([{ id: "f1", removed: ["need"] }]);
});

test("a question whose field left the board is said", async () => {
  theirs = opened({}, { questions: [question({ id: "c", kind: "field", field: "colour", fieldLabel: "Colour" })] });
  await show();
  expect(text()).toContain(en.boardGone("Colour"));
});

test("a form without a title is not shared", async () => {
  theirs = opened({}, { title: "" });
  const office = await show();
  await press(en.share);
  expect(alerts()).toContain(en.titleMissing);
  expect(office.run).toHaveBeenCalledTimes(1);
});

test("a starter is a form at once, and has its own address", async () => {
  theirs = opened({ address: undefined }, { id: "", version: 0, title: "", questions: [] });
  const office = await show("new");
  all(".starters button").find((b) => b.textContent!.includes("Feedback"))!.click();
  await flushPromises();
  await wait(1500);
  expect(changes).toHaveLength(1);
  expect(theirs.form.questions.length).toBeGreaterThan(1);
  expect(office.navigate).toHaveBeenLastCalledWith("f1");
  expect(labels().length).toBe(theirs.form.questions.length);
});

test("leaving a form saves it", async () => {
  const office = await show();
  await type(box(en.title), "Mine");
  await press(en.back);
  expect(office.navigate).toHaveBeenLastCalledWith("");
  expect(theirs.form.title).toBe("Mine");
  expect(office.setUnsaved).toHaveBeenLastCalledWith(false);
});

/** What page.js needs of page.html. */
const publicPage = (questions: string) =>
  `<div class="sheet"><div data-problem hidden></div><form>${questions}<button data-send>Send</button><p data-sent></p></form><span data-kept hidden></span></div>`;

test("trying a form saves it first, and shows the card", async () => {
  const asked: string[] = [];
  commands.ctoup_forms_save = (input) => (asked.push("save"), save(input));
  const open = commands.ctoup_forms_open;
  commands.ctoup_forms_open = (input) => input.view !== "try" ? open(input) : (
    asked.push("page"), { page: publicPage('<label for="q">Need</label><textarea id="q" name="q-need"></textarea>') }
  );
  commands.ctoup_forms_send = (input) => {
    asked.push("try");
    expect(input.test).toBe(true);
    expect(JSON.parse(input.answers)).toEqual({ "q-need": ["Trees"] });
    return { page: '<div class="sheet"><h1>Sent</h1></div>', card: { id: "c1", url: "u", title: "Test: New", tag: "Test", values: [{ label: "From", text: "a@b.co" }] } };
  };
  await show();
  await type(box(en.title), "New");
  await press(en.try);
  await type(all<HTMLTextAreaElement>("[name=q-need]")[0], "Trees");
  await press("Send");
  expect(asked).toEqual(["save", "page", "try"]);
  expect(text()).toContain("Test: New");
  commands.ctoup_forms_delete = () => {
    throw Object.assign(new Error("no"), { code: "cancelled" });
  };
  await press(en.deleteCard);
  expect(text()).toContain("Test: New");
  expect(alerts()).toBe("");
});

test("the list starts with what to do, in the reader's language", async () => {
  await show("", "fr-CA");
  expect(page.text()).toContain(fr.start);
  await press(fr.newForm);
  expect(page.text()).toContain(fr.startFrom);
});

test("a question is asked when another has an answer, and only of those above it", async () => {
  const yes = { key: "y", label: "Yes" };
  theirs = opened({}, {
    questions: [
      { id: "urgent", kind: "choice", label: "Urgent?", choices: [yes, { key: "n", label: "No" }] },
      { id: "when", kind: "date", label: "By when?" },
    ].map((q) => question(q as Partial<Question>)),
  });
  await show();
  box(en.question).focus();
  await flushPromises();
  expect(text()).not.toContain(en.showWhen);
  box(en.question, 1).focus();
  await flushPromises();
  await press(en.showWhen);
  await wait(1500);
  expect(theirs.form.questions[1].show).toEqual({ any: false, rules: [{ question: "urgent", op: "is", value: "y" }] });
  await press(`+ ${en.addCondition}`);
  await type(all<HTMLSelectElement>(`select[aria-label="${en.conditionOp(2)}"]`)[0], "empty");
  await type(all<HTMLSelectElement>(`select[aria-label="${en.allOrAny}"]`)[0], "any");
  await wait(5000);
  expect(theirs.form.questions[1].show).toEqual({ any: true, rules: [expect.anything(), { question: "urgent", op: "empty", value: "" }] });
  box(en.question).focus();
  await flushPromises();
  expect(text()).toContain("“Urgent?” is “Yes” or “Urgent?” is empty");

  await press(en.remove);
  expect(document.querySelector("office-toast")!.shadowRoot!.textContent).toContain(en.removedRules(1));
  await wait(5000);
  expect(theirs.form.questions.map((q) => q.show)).toEqual([null]);
});

test("a question of files has kinds and a number, within those of an answer", async () => {
  theirs = opened({}, { questions: [question({ id: "a", kind: "file", label: "Photos", accept: ["image"], max: 3 })] });
  await show();
  expect(text()).toContain("3 files of 25 MB: images");
  box(en.question).focus();
  await flushPromises();
  await press(`+ ${en.add}`);
  await type(box(en.question, 1), "Attach your plan");
  await wait(1500);
  expect(theirs.form.questions[1]).toMatchObject({ kind: "file", accept: ["image", "pdf", "document", "sheet"] });
  const most = all<HTMLSelectElement>(".fields select")[0];
  expect([...most.options].map((o) => o.value)).toEqual(["1", "2"]);
});

test("a website is kept by the start of its address, once, and its code is there to copy", async () => {
  await show("f1/settings");
  const site = () => all<HTMLInputElement>("#site")[0];
  for (const bad of ["", "http://example.com", "not a site"]) {
    await type(site(), bad);
    await press(en.addSite);
    expect(alerts()).toContain(en.siteWrong);
    expect(site().value).toBe(bad);
  }
  await type(site(), "https://www.Example.com/contact?a=1");
  await press(en.addSite);
  expect(alerts()).not.toContain(en.siteWrong);
  await type(site(), "www.example.com");
  await press(en.addSite);
  expect(alerts()).toContain(en.siteThere);
  await wait(5000);
  expect(theirs.form.sites).toEqual(["https://www.example.com"]);
  expect(all<HTMLTextAreaElement>("#site-code")[0].value).toBe('<script src="https://acme.office.example/go/forms/embed" data-form="f1" async></script>');
  await type(site(), "shop.example.com");
  await press(en.addSite);
  expect(all("#site")).toHaveLength(0);
  expect(text()).toContain(en.sitesFull(2));
  await press(en.removeSite("https://www.example.com"));
  await wait(5000);
  expect(theirs.form.sites).toEqual(["https://shop.example.com"]);
});

test("a form is for some teams, and anonymous without cards", async () => {
  await show("f1/settings");
  const pick = async (css: string) => {
    all<HTMLInputElement>(css)[0].click();
    await flushPromises();
  };
  await pick('input[value="teams"]');
  expect(text()).toContain("Sales");
  expect(text()).not.toContain("Garden");
  expect(text()).not.toContain(en.onWebsiteMore);
  await pick('input[value="t2"]');
  await pick(".apart input");
  await wait(5000);
  expect(theirs.form).toMatchObject({ audience: "teams", teams: ["t2"], anonymous: true, destination: "answers" });
  expect(all<HTMLInputElement>('input[value="cards"]')[0].disabled).toBe(true);
});

test("a member answers a form in the page Forms", async () => {
  const sheet = publicPage('<label for="q">Need</label><textarea id="q" name="q-need"></textarea>');
  let answer: unknown = { page: sheet };
  commands.ctoup_forms_list = () => ({ forms: [], toAnswer: [{ id: "f9", title: "Holidays" }] });
  commands.ctoup_forms_open = (input) => (expect(input).toEqual({ id: "f9", view: "answer" }), answer);
  const office = await show("answer/f9");
  expect(all("[name=q-need]")).toHaveLength(1);
  await type(all<HTMLTextAreaElement>("[name=q-need]")[0], "August");
  expect(office.setUnsaved).toHaveBeenLastCalledWith(true);

  commands.ctoup_forms_send = () => {
    throw new Error("Office does not answer.");
  };
  await press("Send");
  expect(all("[data-problem]")[0].textContent).toContain("Office does not answer.");
  expect(all<HTMLTextAreaElement>("[name=q-need]")[0].value).toBe("August");
  commands.ctoup_forms_send = (input) => (
    expect(input).toEqual({ id: "f9", answers: JSON.stringify({ "q-need": ["August"] }) }),
    { sent: true, page: '<div class="sheet"><h1>Sent</h1></div>' }
  );
  await press("Send");
  expect(office.setUnsaved).toHaveBeenLastCalledWith(false);
  expect(text()).toContain(en.sendAnother);
  await press(en.back);
  expect(office.navigate).toHaveBeenLastCalledWith("");
  expect(page.text()).toContain(en.toAnswer);

  page.unmount();
  answer = { page: "", public: true, edit: true };
  const again = await show("answer/f9");
  expect(again.navigate).toHaveBeenLastCalledWith("f9");
});

test("too few answers to an anonymous form are said, not counted", async () => {
  const counts = { answers: 0, kept: 0, waiting: 0, files: 0, refused: {}, few: true };
  theirs = opened({ counts }, { anonymous: true, destination: "answers" });
  commands.ctoup_forms_answers = (input) => (input.view === "summary" ? { counts, summed: 0, questions: [], anonymous: true } : { answers: [] });
  await show("f1/answers");
  expect(text()).toContain(en.fewAnswersMore);
  expect(text()).not.toContain(`${en.answersOf} (`);
  expect(text()).not.toContain(en.noAnswers);
});
