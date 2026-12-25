import { flushPromises, mount } from "@vue/test-utils";
import { defineParts, OfficeButton, OfficeField, OfficeList, OfficeMenu, OfficeToast } from "office-app-sdk/parts";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import App from "../panel/src/App.vue";
import type { Form, OpenForm } from "../panel/src/service";
import { en, fr } from "../panel/src/words";

defineParts(OfficeButton, OfficeField, OfficeList, OfficeMenu, OfficeToast);

const question = (name: string) =>
  `<div data-question="${name}"><label>${name} <span data-optional>(optional)</span></label><input name="${name}"></div>`;
const shell = (names: string[]) =>
  `<h1 data-title></h1><p data-intro></p><form>${names.map((n) => question(`q-${n}`)).join("")}${question("email")}<button data-send>Send</button></form>`;

const saved = (more: Partial<OpenForm> = {}, form: Partial<Form> = {}): OpenForm => ({
  form: {
    id: "f1",
    version: 1,
    title: "Ask",
    intro: "",
    thanks: "",
    questions: [{ key: "need", label: "Need", required: true }],
    ...form,
  },
  address: "https://acme.office.example/go/forms/f1",
  fields: ["need", "budget"].map((key) => ({
    key,
    label: key,
    kind: "text",
    html: question(`q-${key}`),
  })),
  page: shell(["need"]),
  css: "",
  counts: { answers: 0, waiting: 0, refused: {} },
  limits: { title: 100, intro: 1000, thanks: 500, questions: 20 },
  ...more,
});

let commands: Record<string, (input: any) => unknown>;
let refresh: (() => void)[];
let page: ReturnType<typeof mount>;

async function show(path = "f1", locale = "en") {
  const office = {
    context: { locale, page: { path } },
    run: vi.fn(async (key: string, input: unknown) => commands[key](input)),
    navigate: vi.fn(),
    onNavigate: () => () => {},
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

const press = async (text: string) => {
  const button = page.findAll("office-button, button").find((b) => b.text() === text)!;
  await button.trigger("click");
  await flushPromises();
};
const type = (label: string, value: string) => {
  const field = page.find<HTMLInputElement>(`office-field[label="${label}"]`);
  field.element.value = value;
  field.element.dispatchEvent(new Event("input"));
  return flushPromises();
};
const preview = () => page.find(".preview").element.shadowRoot!;

beforeEach(() => {
  refresh = [];
  commands = { ctoup_forms_open: () => saved(), ctoup_forms_list: () => ({ forms: [] }) };
});
afterEach(() => page.unmount());

test("what is typed while a save is on its way stays, and is not saved", async () => {
  let done = (_: OpenForm) => {};
  commands.ctoup_forms_save = () => new Promise((ok) => (done = ok));
  const office = await show();
  await type("Title", "First");
  await press(en.save);
  await type("Title", "First and more");
  done(saved({}, { title: "First", version: 2 }));
  await flushPromises();
  expect(page.find('office-field[label="Title"]').element).toHaveProperty("value", "First and more");
  expect(page.text()).toContain(en.notSaved);
  commands.ctoup_forms_save = (input) => {
    expect(JSON.parse(input.form)).toMatchObject({ version: 2, title: "First and more" });
    return saved({}, { title: "First and more", version: 3 });
  };
  await press(en.save);
  expect(page.text()).not.toContain(en.notSaved);
  expect(office.setUnsaved).toHaveBeenLastCalledWith(false);
});

test("a refusal is shown, and what was typed is kept until they say otherwise", async () => {
  commands.ctoup_forms_save = () => {
    throw new Error("Somebody else saved this form.");
  };
  await show();
  await type("Title", "Mine");
  await press(en.save);
  expect(page.find("[role=alert]").text()).toContain("Somebody else saved this form.");
  expect(page.text()).toContain(en.notSaved);
  await press(en.last);
  expect(page.find('office-field[label="Title"]').element).toHaveProperty("value", "Ask");
  expect(page.find("[role=alert]").exists()).toBe(false);
});

test("a form without a title is not sent", async () => {
  const office = await show();
  await type("Title", " ");
  await press(en.save);
  expect(office.run).toHaveBeenCalledTimes(1);
  expect(page.find('office-field[label="Title"]').element).toHaveProperty("error", en.titleMissing);
});

test("a question whose field left the board is said, and left out of the preview", async () => {
  commands.ctoup_forms_open = () =>
    saved({}, { questions: [{ key: "colour", label: "Colour", required: false }, { key: "need", label: "Need", required: false }] });
  await show();
  expect(page.text()).toContain(en.gone("Colour"));
  expect([...preview().querySelectorAll("[data-question]")].map((q) => q.getAttribute("data-question"))).toEqual(["q-need", "email"]);
});

test("the preview follows the questions, and keeps what was tried in them", async () => {
  await show();
  preview().querySelector<HTMLInputElement>("[name=q-need]")!.value = "Trees";
  await press("+ budget");
  const names = () => [...preview().querySelectorAll("[data-question]")].map((q) => q.getAttribute("data-question"));
  expect(names()).toEqual(["q-need", "q-budget", "email"]);
  await page.find(`office-button[label="${en.up("budget")}"]`).trigger("click");
  expect(names()).toEqual(["q-budget", "q-need", "email"]);
  expect(preview().querySelector<HTMLInputElement>("[name=q-need]")!.value).toBe("Trees");
  const optional = preview().querySelector<HTMLElement>("[data-question=q-budget] [data-optional]")!;
  expect(optional.hidden).toBe(false);
  await page.findAll(".tick input")[0].setValue(true);
  expect(optional.hidden).toBe(true);
});

test("trying a form saves it first, and shows the card", async () => {
  const asked: string[] = [];
  commands.ctoup_forms_save = () => (asked.push("save"), saved({}, { title: "New", version: 2 }));
  commands.ctoup_forms_try = (input) => {
    asked.push("try");
    expect(JSON.parse(input.answers)).toMatchObject({ "q-need": [""], email: [""] });
    return { page: "<h1 data-title>Sent</h1>", card: { id: "c1", url: "u", title: "Test: New", tag: "Test", values: [{ label: "From", text: "a@b.co" }] } };
  };
  await show();
  await type("Title", "New");
  preview().querySelector<HTMLElement>("[data-send]")!.click();
  await flushPromises();
  expect(asked).toEqual(["save", "try"]);
  expect(page.text()).toContain("Test: New");
  commands.ctoup_forms_delete_test = () => {
    throw Object.assign(new Error("no"), { code: "cancelled" });
  };
  await press(en.deleteCard);
  expect(page.text()).toContain("Test: New");
  expect(page.find("[role=alert]").exists()).toBe(false);
});

test("news from the service does not touch what is being typed", async () => {
  await show();
  await type("Title", "Mine");
  commands.ctoup_forms_open = () => saved({ counts: { answers: 3, waiting: 1, refused: { email: 2, robot: 1 } } }, { title: "Theirs" });
  refresh.forEach((cb) => cb());
  await flushPromises();
  expect(page.find('office-field[label="Title"]').element).toHaveProperty("value", "Mine");
  expect(page.text()).toContain(en.waiting(1));
  expect(page.text()).toContain(en.refusedTitle(3));
  expect(page.text()).toContain(en.reasons.email(2));
});

test("the list starts with what to do, in the reader's language", async () => {
  await show("", "fr-CA");
  expect(page.text()).toContain(fr.start);
  await press(fr.newForm);
  expect(page.text()).toContain(fr.preview);
});
