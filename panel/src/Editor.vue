<script setup lang="ts">
import { computed, inject, nextTick, onUnmounted, reactive, ref, useTemplateRef } from "vue";
import { withoutLost } from "./conditions";
import { provideEditing } from "./context";
import type { Draft } from "./draft";
import { guess } from "./guess";
import QuestionEdit from "./QuestionEdit.vue";
import { newKey, question, type Kind } from "./service";
import Sheet from "./Sheet.vue";
import type { en } from "./words";
import Words from "./Words.vue";

/** The form, changed where people will read it. */
const { draft, w } = defineProps<{ draft: Draft; w: typeof en }>();
const say = inject<(sentence: string, undo?: () => void) => void>("say")!;
const yesNo = inject<string[]>("yesNo")!;

/** What a question of files takes at first. */
const USUAL = ["image", "pdf", "document", "sheet"];

const { about } = draft;
const form = computed(() => draft.mine);
const questions = computed(() => form.value.questions);
const limits = about.limits;
const page = about.words;
provideEditing(
  reactive({
    w,
    page,
    limits,
    fields: computed(() => about.fields),
    asked: computed(
      () => new Set(questions.value.filter((q) => q.kind === "field").map((q) => q.field))
    ),
    answers: computed(() => about.counts.answers),
    questions,
    fileKinds: about.fileKinds,
  })
);

const open = ref("");
const heard = ref("");
/** The questions whose kind nobody picked: their words propose one. */
const free = reactive(new Set<string>());
const proposed = ref("");
const list = useTemplateRef<HTMLElement>("list");
const top = useTemplateRef<HTMLElement>("top");
const full = computed(() => questions.value.length >= limits.questions);
const asksEmail = computed(() =>
  questions.value.some((q) => q.kind === "email" && q.reply)
);
const known = (id: string) =>
  about.counts.answers > 0 && draft.base.questions.some((q) => q.id === id);
const nameOf = (q: { label: string; fieldLabel: string }) =>
  q.label || q.fieldLabel || w.question;

const boxOf = (id: string) =>
  list.value?.querySelector<HTMLElement>(`[data-id="${id}"]`);

async function go(id: string) {
  open.value = id;
  await nextTick();
  boxOf(id)?.querySelector("textarea")?.focus();
}

/** Adds one after the question that is open. Its words may be typed already. */
function add(label = "") {
  if (full.value) return void say(w.full(limits.questions));
  const q = question({ label });
  const at = questions.value.findIndex((o) => o.id === open.value);
  questions.value.splice(at < 0 ? questions.value.length : at + 1, 0, q);
  free.add(q.id);
  void go(q.id);
}

function next(id: string) {
  const at = questions.value.findIndex((q) => q.id === id);
  const after = questions.value[at + 1];
  if (after && !after.label) return void go(after.id);
  open.value = id;
  add();
}

function setKind(id: string, kind: Kind, field = "") {
  const q = questions.value.find((o) => o.id === id)!;
  Object.assign(q, {
    kind,
    field,
    fieldLabel: about.fields.find((f) => f.key === field)?.label ?? "",
    min: null,
    max: null,
    reply: kind === "email" && !asksEmail.value,
    accept: kind === "file" ? USUAL.slice() : [],
  });
  if (kind === "title") forgetRules();
  const two = () => [
    { key: newKey(), label: "" },
    { key: newKey(), label: "" },
  ];
  if (["choice", "choices", "list", "ranking", "grid"].includes(kind)) {
    if (!q.choices.length) q.choices = two();
    if (kind === "grid" && !q.rows.length) q.rows = two();
  }
}

/** The conditions of the others that read a question go with it. */
function forgetRules() {
  const next = withoutLost(questions.value);
  const lost = questions.value.filter((q, i) => next[i] !== q);
  const were = lost.map((q) => [q, q.show] as const);
  next.forEach((q, i) => (questions.value[i].show = q.show));
  return were;
}

function pickKind(id: string, kind: Kind, field: string) {
  free.delete(id);
  if (proposed.value === id) proposed.value = "";
  setKind(id, kind, field);
}

function setLabel(id: string, label: string) {
  const q = questions.value.find((o) => o.id === id)!;
  q.label = label;
  if (!free.has(id)) return;
  const kind = guess(label);
  if (kind === q.kind) return;
  q.choices =
    kind === "choice" ? yesNo.map((label) => ({ key: newKey(), label })) : [];
  setKind(id, kind);
  proposed.value = kind === "short" ? "" : id;
  heard.value = w.announced(w.kinds[kind]);
}

function remove(id: string) {
  const at = questions.value.findIndex((q) => q.id === id);
  const [gone] = questions.value.splice(at, 1);
  const were = forgetRules();
  const near = questions.value[Math.min(at, questions.value.length - 1)];
  if (near) void go(near.id);
  say(were.length ? w.removedRules(were.length) : w.removed, () => {
    if (questions.value.some((q) => q.id === id)) return;
    questions.value.splice(at, 0, gone);
    for (const [q, show] of were) q.show = show;
    void go(id);
  });
}

function put(from: number, to: number) {
  if (from === to) return;
  const all = questions.value;
  const [q] = all.splice(from, 1);
  all.splice(to, 0, q);
  heard.value = w.moved(nameOf(q), to + 1, all.length);
}

async function move(at: number, by: -1 | 1) {
  const { id } = questions.value[at];
  put(at, at + by);
  await nextTick();
  const button = boxOf(id)?.querySelector<HTMLElement>(`[data-move="${by}"]`);
  button?.focus();
  button?.scrollIntoView({ block: "nearest" });
}

/** What is dragged: the questions stay in their place until it is dropped. */
const drag = ref<{ from: number; to: number; dy: number }>();
let stop = () => {};

function grab(e: PointerEvent, from: number) {
  if (e.button) return;
  e.preventDefault();
  // Or Escape goes to Office, which holds this frame.
  window.focus();
  const startY = e.clientY + window.scrollY;
  let y = e.clientY;
  drag.value = { from, to: from, dy: 0 };
  const follow = () => {
    const edge = y < 90 ? -1 : y > window.innerHeight - 50 ? 1 : 0;
    if (edge) window.scrollBy(0, edge * 12);
    const at = drag.value!;
    at.dy = y + window.scrollY - startY;
    const boxes = [...list.value!.children].map((b) => b.getBoundingClientRect());
    at.to = boxes.filter(
      (b, i) => i !== from && b.top + b.height / 2 < y
    ).length;
    frame = requestAnimationFrame(follow);
  };
  let frame = requestAnimationFrame(follow);
  const over = new AbortController();
  stop = () => {
    cancelAnimationFrame(frame);
    over.abort();
    drag.value = undefined;
  };
  const on = <K extends keyof WindowEventMap>(
    what: K,
    act: (e: WindowEventMap[K]) => void
  ) =>
    window.addEventListener(what, act, { signal: over.signal, capture: true });
  on("pointermove", (e) => (y = e.clientY));
  on("pointercancel", () => stop());
  on("keydown", (e) => {
    if (e.key !== "Escape") return;
    e.preventDefault();
    e.stopPropagation();
    stop();
  });
  on("pointerup", (e) => {
    y = e.clientY;
    cancelAnimationFrame(frame);
    follow();
    const { to } = drag.value!;
    stop();
    put(from, to);
  });
}
onUnmounted(() => stop());

/** Where the line that says where it goes is drawn. */
function mark(i: number) {
  const d = drag.value;
  if (!d || d.to === d.from) return "";
  const at = d.to < d.from ? d.to : d.to + 1;
  if (i === at) return "before";
  return i === at - 1 && i === questions.value.length - 1 ? "after" : "";
}

/** A tap anywhere on a question opens it. */
function tap(e: Event, id: string) {
  const [on] = e.composedPath() as Element[];
  if (open.value !== id && !on.closest("textarea, button, select, .handle"))
    void go(id);
}

function focusTitle() {
  top.value?.querySelector("textarea")?.focus();
}
defineExpose({ focusTitle, go });
</script>

<template>
  <Sheet>
    <div class="sheet">
      <header v-if="about.org" class="org">
        <img v-if="about.logo" :src="about.logo" alt="" /><span>{{
          about.org
        }}</span>
      </header>
      <div ref="top">
        <Words
          v-model="form.title"
          look="title"
          :name="w.title"
          :placeholder="w.titlePlaceholder"
          :max="limits.title"
          @enter="questions[0] && go(questions[0].id)"
        />
        <Words
          v-model="form.intro"
          look="intro"
          multiline
          :name="w.intro"
          :placeholder="w.introPlaceholder"
          :max="limits.intro"
        />
      </div>
      <ol ref="list" :aria-label="w.questions" :class="{ dragging: drag }">
        <li
          v-for="(q, i) in questions"
          :key="q.id"
          :data-id="q.id"
          :class="[mark(i), { held: drag?.from === i }]"
          :style="
            drag?.from === i ? { transform: `translateY(${drag.dy}px)` } : {}
          "
          @focusin="open = q.id"
          @click="tap($event, q.id)"
        >
          <QuestionEdit
            :q
            :open="open === q.id"
            :known="known(q.id)"
            :first="i === 0"
            :last="i === questions.length - 1"
            :proposed="proposed === q.id"
            @label="setLabel(q.id, $event)"
            @kind="(kind, field) => pickKind(q.id, kind, field)"
            @next="next(q.id)"
            @remove="remove(q.id)"
            @move="move(i, $event)"
            @grab="grab($event, i)"
          />
        </li>
      </ol>
      <button type="button" class="add" :disabled="full" @click="add()">
        + {{ w.add }}
      </button>
      <p v-if="full" class="hint">{{ w.full(limits.questions) }}</p>
      <div v-if="!asksEmail" class="question ours">
        <p class="like-label">{{ page.email }}</p>
        <p class="hint">{{ page.emailHint }}</p>
        <div inert><input type="text" /></div>
        <p class="note">{{ w.emailOurs }}</p>
      </div>
      <div inert class="end-of-form">
        <button type="button">{{ page.send }}</button>
        <p class="hint">{{ page.privacy }}</p>
      </div>
      <p class="sr" role="status">{{ heard }}</p>
    </div>
  </Sheet>
  <h2 class="after">{{ w.after }}</h2>
  <Sheet>
    <div class="sheet small">
      <p class="like-title">{{ page.sent }}</p>
      <Words
        v-model="form.thanks"
        look="intro"
        multiline
        :name="w.thanks"
        :placeholder="page.thanks"
        :max="limits.thanks"
      />
    </div>
  </Sheet>
</template>
