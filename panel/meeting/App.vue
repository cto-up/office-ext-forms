<script setup lang="ts">
import type { AppElement, AppOp } from "office-app-sdk";
import { onUnmounted, provide, ref } from "vue";
import Blocks from "../src/Blocks.vue";
import Preview from "../src/Preview.vue";
import { sending } from "../src/sending";
import type { Counts, Office as Page, Summary, ToAnswer } from "../src/service";
import { wordsIn as pageWords } from "../src/words";
import { wordsIn } from "./words";

/** The part of the SDK this panel uses. */
interface Office {
  context: { locale: string; guest: boolean; theme: { dark: boolean } };
  elements: Record<string, AppElement>;
  canEdit: boolean;
  run<T>(command: string, input?: unknown): Promise<T>;
  apply(ops: AppOp[]): Promise<unknown>;
  onChange(cb: () => void): () => void;
  onTheme(cb: (theme: { dark: boolean }) => void): () => void;
}
interface Panel {
  form?: { id: string; title: string };
  page?: string;
  why?: string;
  mine?: boolean;
  anonymous?: boolean;
  counts?: Counts;
  shown?: boolean;
  results?: Summary;
  team?: boolean;
  forms: ToAnswer[];
}

const AGAIN = 15_000;
const { app } = defineProps<{ app: Office }>();
const { locale, guest } = app.context;
const w = wordsIn(locale);
const words = pageWords(locale);

const panel = ref<Panel>();
/** The form as it was first shown: asking again loses nothing that is typed. */
const page = ref("");
const problem = ref("");
const busy = ref(false);
const dark = ref(app.context.theme.dark);
provide("dark", dark);

function take(now: Panel) {
  if (now.form?.id !== panel.value?.form?.id || !page.value) page.value = now.page ?? "";
  panel.value = now;
  problem.value = "";
}

let asked = 0;
async function load() {
  const mine = ++asked;
  try {
    const now = await app.run<Panel>("ctoup_forms_open", { view: "meeting" });
    if (mine === asked) take(now);
  } catch (e) {
    if (mine === asked && !panel.value) problem.value = (e as Error).message || words.failed;
  }
}

async function host(what: string, id: string) {
  if (busy.value) return;
  busy.value = true;
  try {
    const now = await app.run<Panel>("ctoup_forms_meeting", { do: what, id });
    asked++;
    take(now);
    // The others ask the service what this was: the state itself says nothing.
    await app.apply([{ op: "put", id: "signal", element: { type: "signal", at: new Date().toISOString() } }]);
  } catch (e) {
    problem.value = (e as Error).message || words.failed;
  } finally {
    busy.value = false;
  }
}

async function send(body: FormData) {
  try {
    const t = await sending(app as unknown as Page, panel.value!.form!.id, false).send(body);
    if (t.sent) void load();
    return { html: t.page, done: !!t.sent };
  } catch (e) {
    throw { sentence: (e as Error).message || words.failed };
  }
}
const noFiles = async () => [];

void load();
onUnmounted(app.onChange(load));
onUnmounted(app.onTheme((t) => (dark.value = t.dark)));
const timer = setInterval(() => {
  const p = panel.value;
  if (p?.form && (p.mine || p.shown) && !p.anonymous && !document.hidden) void load();
}, AGAIN);
onUnmounted(() => clearInterval(timer));
</script>

<template>
  <main class="meeting">
    <div v-if="problem" class="note wrong" role="alert">
      <p>{{ problem }}</p>
      <office-button @click="load">{{ words.retry }}</office-button>
    </div>
    <p v-if="!panel && !problem" class="start muted" role="status">{{ words.loading }}</p>
    <template v-else-if="panel && !panel.form">
      <template v-if="panel.forms.length">
        <h1>{{ w.pick }}</h1>
        <p class="muted">{{ w.pickMore }}</p>
        <office-list :label="w.pick" pick :items="panel.forms" @pick="host('add', $event.detail.id)" />
      </template>
      <p v-else class="start" role="status">{{ guest ? w.waiting : panel.team ? w.noForms : w.noTeam }}</p>
    </template>
    <template v-else-if="panel?.form">
      <section v-if="panel.mine" class="note host" aria-labelledby="host">
        <h2 id="host">{{ w.yours }}</h2>
        <p role="status">{{ panel.counts?.few ? w.few : w.came(panel.counts?.answers ?? 0) }}</p>
        <p v-if="!panel.shown" class="muted">{{ panel.anonymous ? w.beforeAnonymous : w.before }}</p>
        <div class="row wrap">
          <office-button v-if="!panel.shown" look="primary" @click="host('show', panel.form.id)">{{ w.show }}</office-button>
          <office-button v-else @click="host('hide', panel.form.id)">{{ w.hide }}</office-button>
          <office-button @click="host('end', panel.form.id)">{{ w.end }}</office-button>
        </div>
      </section>
      <section v-if="panel.results" class="results" aria-labelledby="results">
        <h2 id="results">{{ w.results }}: {{ panel.form.title }}</h2>
        <p v-if="panel.results.counts.few" class="muted">{{ w.fewMore }}</p>
        <p v-else-if="!panel.results.summed" class="muted">{{ w.none }}</p>
        <Blocks v-else :questions="panel.results.questions" :summed="panel.results.summed" :locale :w="words" />
      </section>
      <p v-if="panel.why" class="note">{{ panel.why }}</p>
      <Preview v-else-if="page" :key="panel.form.id" :page :send :pick="noFiles" />
    </template>
  </main>
</template>

<style>
.meeting {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 1rem;
  max-width: 46rem;
  margin: 0 auto;
  padding: 0.75rem;
}
.meeting :is(h1, h2) {
  margin: 0;
  font-size: 1.125rem;
  overflow-wrap: anywhere;
}
.meeting .note {
  margin: 0;
}
.host {
  display: grid;
  gap: 0.5rem;
}
.results > * + * {
  margin-top: 0.75rem;
}
</style>
