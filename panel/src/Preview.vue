<script setup lang="ts">
import { onMounted, useTemplateRef, watch } from "vue";
import type { Answers, Field, Form } from "./service";

/**
 * The public page itself, drawn by the service: its style stays inside the
 * shadow root. What the author changes moves the service's own questions, so
 * nothing here is a second version of the page.
 */
const { page, css, form, fields, placeholder } = defineProps<{
  page: string;
  css: string;
  form: Form;
  fields: Field[];
  placeholder: string;
}>();
const emit = defineEmits<{ send: [answers: Answers] }>();

const frame = useTemplateRef<HTMLElement>("frame");
let root: ShadowRoot;
const questions = new Map<string, HTMLElement>();

const find = <T extends HTMLElement>(what: string) =>
  root.querySelector<T>(what);

function questionOf(key: string): HTMLElement | undefined {
  const known = questions.get(key);
  if (known) return known;
  const field = fields.find((f) => f.key === key);
  if (!field) return undefined;
  const box = document.createElement("template");
  box.innerHTML = field.html;
  const made = box.content.firstElementChild as HTMLElement;
  questions.set(key, made);
  return made;
}

function mount() {
  root.innerHTML = `<style></style>${page}`;
  root.querySelector("style")!.textContent = css;
  questions.clear();
  for (const q of root.querySelectorAll<HTMLElement>("[data-question^='q-']"))
    questions.set(q.dataset.question!.slice(2), q);
  compose();
}

function compose() {
  const email = find("[data-question=email]");
  if (!email) return;
  const title = find("[data-title]")!;
  title.textContent = form.title || placeholder;
  title.style.opacity = form.title ? "" : "0.6";
  const intro = find("[data-intro]")!;
  intro.textContent = form.intro;
  intro.hidden = !form.intro.trim();
  const asked = form.questions.flatMap((q) => {
    const el = questionOf(q.key);
    if (!el || !fields.some((f) => f.key === q.key)) return [];
    el.querySelector<HTMLElement>("[data-optional]")!.hidden = q.required;
    return [el];
  });
  for (const q of root.querySelectorAll<HTMLElement>("[data-question^='q-']"))
    if (!asked.includes(q)) q.remove();
  // One that is in its place is left alone: moving it takes the focus off it.
  let next: Element = email;
  for (const el of asked.reverse()) {
    if (el.nextElementSibling !== next) next.before(el);
    next = el;
  }
}

function send() {
  const answers: Answers = {};
  for (const el of root.querySelectorAll<HTMLInputElement>(
    "input[name], textarea, select"
  ))
    if (!["checkbox", "radio"].includes(el.type) || el.checked)
      (answers[el.name] ??= []).push(el.value);
  emit("send", answers);
}

const inputs =
  "[data-question] :is(input, textarea, select):not([type=hidden])";

function click(e: Event) {
  const [target] = e.composedPath() as HTMLElement[];
  if (target.closest("[data-send]")) {
    e.preventDefault();
    send();
  }
  const to = target.closest("a")?.getAttribute("href");
  if (to?.startsWith("#")) {
    e.preventDefault();
    root.getElementById(to.slice(1))?.focus();
  }
}

// The frame may not send a form: Enter says nothing there without this.
function key(e: KeyboardEvent) {
  const [target] = e.composedPath() as HTMLElement[];
  if (e.key === "Enter" && target instanceof HTMLInputElement) {
    e.preventDefault();
    send();
  }
}

onMounted(() => {
  root = frame.value!.attachShadow({ mode: "open" });
  root.addEventListener("click", click);
  root.addEventListener("keydown", key as EventListener);
  mount();
});
watch(() => [page, css], mount);
watch(() => [form, fields], compose, { deep: true });

defineExpose({
  reset: mount,
  focusFirst: () => find(inputs)?.focus(),
  focusWrong: () => find("[autofocus]")?.focus(),
  typed: () =>
    [...root.querySelectorAll<HTMLInputElement>(inputs)].some((el) =>
      ["checkbox", "radio"].includes(el.type) ? el.checked : el.value
    ),
});
</script>

<template><div ref="frame" class="preview" /></template>
