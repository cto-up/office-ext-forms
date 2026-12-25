<script setup lang="ts">
import { inject, nextTick, ref, useTemplateRef } from "vue";
import { counted } from "./draft";
import Preview from "./Preview.vue";
import type { Answers, Office, TestCard, Tried } from "./service";
import type { en } from "./words";

/** The whole way of a visitor, by the author: the same page, a card marked Test. */
const { id, app, w } = defineProps<{ id: string; app: Office; w: typeof en }>();
const say = inject<(sentence: string) => void>("say")!;

const page = ref("");
const card = ref<TestCard>();
const sent = ref(false);
const busy = ref(false);
const problem = ref("");
const result = useTemplateRef<HTMLElement>("result");
const refusal = (e: unknown) => (e as Error).message || w.failed;

async function start() {
  card.value = undefined;
  sent.value = false;
  problem.value = "";
  page.value = "";
  try {
    page.value = (await app.run<Tried>("ctoup_forms_page", { id })).page;
  } catch (e) {
    problem.value = refusal(e);
  }
}

async function send(answers: Answers) {
  if (busy.value) return;
  busy.value = true;
  problem.value = "";
  counted();
  try {
    const t = await app.run<Tried>("ctoup_forms_try", {
      id,
      answers: JSON.stringify(answers),
    });
    page.value = t.page;
    card.value = t.card;
    sent.value = !!t.card;
    if (!t.card) return;
    await nextTick();
    // After the page has taken the focus, as it does for a visitor.
    setTimeout(() => result.value?.focus());
  } catch (e) {
    problem.value = refusal(e);
  } finally {
    busy.value = false;
  }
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
        {{ busy ? w.sending : sent ? "" : w.tryHint }}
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
      <office-button v-if="sent" @click="start">{{ w.tryAgain }}</office-button>
    </aside>
    <main>
      <Preview v-if="page" :page @send="send" />
      <p v-else-if="!problem" class="start muted" role="status">{{ w.loading }}</p>
    </main>
  </div>
</template>
