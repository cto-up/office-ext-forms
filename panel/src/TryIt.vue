<script setup lang="ts">
import { inject, ref, useTemplateRef } from "vue";
import { counted } from "./draft";
import Preview from "./Preview.vue";
import type { Office, Shown, TestCard, Tried } from "./service";
import type { en } from "./words";

/** The whole way of a visitor, by the author: the same page, a card marked Test. */
const { id, app, w, cards } = defineProps<{
  id: string;
  app: Office;
  w: typeof en;
  /** Each answer makes a card. */
  cards: boolean;
}>();
const say = inject<(sentence: string) => void>("say")!;

const page = ref("");
const card = ref<TestCard>();
const kept = ref<Shown[]>();
const sent = ref(false);
const busy = ref(false);
const problem = ref("");
const result = useTemplateRef<HTMLElement>("result");
const refusal = (e: unknown) => (e as Error).message || w.failed;

async function start() {
  card.value = undefined;
  kept.value = undefined;
  sent.value = false;
  problem.value = "";
  page.value = "";
  try {
    page.value = (await app.run<Tried>("ctoup_forms_page", { id })).page;
  } catch (e) {
    problem.value = refusal(e);
  }
}

async function send(body: FormData) {
  busy.value = true;
  problem.value = "";
  counted();
  try {
    const answers: Record<string, string[]> = {};
    for (const [name, value] of body) (answers[name] ??= []).push(String(value));
    const files = Object.values(answers).flat().filter((v) => picked.has(v));
    const t = await app.run<Tried>("ctoup_forms_try", {
      id,
      answers: JSON.stringify(answers),
      ...(files.length ? { files } : {}),
    });
    card.value = t.card;
    kept.value = t.answer;
    sent.value = !!(t.card || t.answer);
    // After the page has taken the focus, as it does for a visitor.
    if (sent.value) setTimeout(() => result.value?.focus());
    return { html: t.page, done: sent.value };
  } catch (e) {
    throw { sentence: refusal(e) };
  } finally {
    busy.value = false;
  }
}

const picked = new Set<string>();
async function pick(max: number) {
  const files = await app.pickFiles({ max }).catch(() => []);
  for (const f of files) picked.add(f.id);
  return files;
}

async function deleteCard() {
  counted();
  try {
    await app.run("ctoup_forms_delete_test", { card: card.value!.id });
    card.value = undefined;
    say(w.cardDeleted);
  } catch (e) {
    if ((e as { code?: string }).code !== "cancelled") problem.value = refusal(e);
  }
}
void start();
</script>

<template>
  <div class="panes">
    <aside :aria-label="w.tryTitle">
      <h2>{{ w.tryTitle }}</h2>
      <p class="muted" role="status">
        {{ busy ? w.sending : sent ? "" : cards ? w.tryHint : w.tryHintKept }}
      </p>
      <div v-if="problem" class="note wrong" role="alert">
        <p>{{ problem }}</p>
        <office-button v-if="!page" @click="start">{{ w.retry }}</office-button>
      </div>
      <section v-if="card" class="card" aria-labelledby="card">
        <h3 id="card" ref="result" tabindex="-1">{{ w.testCard }}</h3>
        <p>
          <span class="tag">{{ card.tag }}</span> <b>{{ card.title }}</b>
        </p>
        <dl>
          <template v-for="(v, i) in card.values" :key="i">
            <dt>{{ v.label }}</dt>
            <dd>{{ v.text }}</dd>
          </template>
        </dl>
        <div class="row wrap">
          <office-button @click="app.openLink(card.url).catch(() => {})">{{
            w.openCard
          }}</office-button>
          <office-button look="delete" @click="deleteCard">{{
            w.deleteCard
          }}</office-button>
        </div>
      </section>
      <section v-else-if="kept" class="card" aria-labelledby="kept">
        <h3 id="kept" ref="result" tabindex="-1">{{ w.testKept }}</h3>
        <dl>
          <template v-for="(v, i) in kept" :key="i">
            <dt>{{ v.label }}</dt>
            <dd>{{ v.text }}</dd>
          </template>
        </dl>
      </section>
      <office-button v-if="sent" @click="start">{{ w.tryAgain }}</office-button>
    </aside>
    <main>
      <Preview v-if="page" :page :send :pick />
      <p v-else-if="!problem" class="start muted" role="status">{{ w.loading }}</p>
    </main>
  </div>
</template>
