<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, useTemplateRef } from "vue";
import AnswerRow from "./AnswerRow.vue";
import Blocks from "./Blocks.vue";
import type {
  AppFile,
  Answered,
  Office,
  SomeAnswers,
  Summary,
} from "./service";
import type { en } from "./words";

/** The answers of a form: added up by question, then one by one. */
const { id, app, w } = defineProps<{ id: string; app: Office; w: typeof en }>();

const summary = ref<Summary>();
const list = ref<Answered[]>([]);
const next = ref<string>();
const problem = ref("");
const said = ref("");
/** Where the next file starts, when all did not fit in one. */
const rest = ref<{ format: string; before: string }>();
const rows = useTemplateRef<HTMLElement>("rows");

const kept = computed(() => summary.value?.counts.kept ?? 0);
const came = computed(() => summary.value?.counts.answers ?? 0);

const read = (before?: string) =>
  app.run<SomeAnswers>("ctoup_forms_answers", {
    id,
    view: "answers",
    ...(before ? { before } : {}),
  });

async function load() {
  problem.value = "";
  try {
    const [s, some] = await Promise.all([
      app.run<Summary>("ctoup_forms_answers", { id, view: "summary" }),
      read(),
    ]);
    summary.value = s;
    // Those shown below stay, with the new ones above.
    const first = new Set(some.answers.map((a) => a.id));
    const last = some.answers.at(-1);
    const older = list.value.filter(
      (a) => !s.anonymous && !first.has(a.id) && last && Number(a.id) < Number(last.id)
    );
    list.value = [...some.answers, ...older];
    if (!older.length) next.value = some.next;
  } catch (e) {
    problem.value = (e as Error).message || w.failed;
  }
}

async function more() {
  problem.value = "";
  const at = list.value.length;
  try {
    const some = await read(next.value);
    list.value.push(...some.answers);
    next.value = some.next;
    await nextTick();
    rows.value?.querySelectorAll("summary")[at]?.focus();
  } catch (e) {
    problem.value = (e as Error).message || w.failed;
  }
}

async function save(format: string, before = "") {
  problem.value = "";
  rest.value = undefined;
  said.value = w.exporting;
  try {
    const out = await app.run<{ file: AppFile; answers: number; next: string }>(
      "ctoup_forms_export",
      { id, format, ...(before ? { before } : {}) }
    );
    said.value = w.exported(out.answers, out.file.name);
    if (out.next) rest.value = { format, before: out.next };
    await app.saveFile(out.file.id);
  } catch (e) {
    const { code, message } = e as { code?: string; message?: string };
    if (code === "cancelled") return void (said.value = "");
    said.value = "";
    problem.value = message || w.failed;
  }
}

void load();
onUnmounted(app.onRefresh(load));
</script>

<template>
  <main class="answers">
    <div v-if="problem" class="note wrong" role="alert">
      <p>{{ problem }}</p>
      <office-button @click="load">{{ w.retry }}</office-button>
    </div>
    <p v-if="!summary && !problem" class="start muted" role="status">
      {{ w.loading }}
    </p>
    <section v-else-if="summary?.counts.few" class="start">
      <h2>{{ w.fewAnswers }}</h2>
      <p>{{ w.fewAnswersMore }}</p>
    </section>
    <section v-else-if="summary && !came" class="start">
      <h2>{{ w.noAnswers }}</h2>
      <p>{{ w.noAnswersMore }}</p>
    </section>
    <template v-else-if="summary">
      <header class="bar">
        <h2 class="grow">{{ w.answers(came) }}</h2>
        <office-menu
          v-if="kept"
          :label="w.export"
          :items="[
            { id: 'xlsx', label: w.excel },
            { id: 'csv', label: w.csv },
          ]"
          @pick="save($event.detail.id)"
          >{{ w.export }}</office-menu
        >
      </header>
      <p v-if="summary.anonymous" class="muted">{{ w.anonymousMore }}</p>
      <p class="said" role="status">{{ said }}</p>
      <p v-if="rest" class="note">
        {{ w.exportRest }}
        <office-button @click="save(rest.format, rest.before)">{{
          w.exportNext
        }}</office-button>
      </p>
      <p v-if="summary.summed < came" class="note">
        {{ w.onlyKept(summary.summed, came) }}
      </p>

      <Blocks :questions="summary.questions" :summed="summary.summed" :locale="app.context.locale" :w />

      <template v-if="list.length">
        <h2>{{ w.eachAnswer }}</h2>
        <div ref="rows">
          <AnswerRow v-for="a in list" :key="a.id" :a :app :w />
        </div>
        <p v-if="next" class="below">
          <office-button @click="more">{{ w.showMore }}</office-button>
        </p>
      </template>
    </template>
  </main>
</template>
