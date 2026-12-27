<script setup lang="ts">
import { inject, nextTick, onMounted, ref, useTemplateRef } from "vue";
import type { OfficeField } from "office-ext-sdk/parts";
import AnswerRow from "./AnswerRow.vue";
import type { Answered, Office, SomeAnswers } from "./service";
import type { en } from "./words";

/** What one person sent to the forms of the team, to show it or to erase it. */
const { app, w } = defineProps<{ app: Office; w: typeof en }>();
const emit = defineEmits<{ back: [] }>();
const say = inject<(sentence: string) => void>("say")!;

const email = ref("");
/** The address whose answers are shown. */
const of = ref("");
const list = ref<Answered[]>([]);
const total = ref<number>();
const next = ref<string>();
const cards = ref<string[]>([]);
const problem = ref("");
const box = useTemplateRef<OfficeField>("box");
const result = useTemplateRef<HTMLElement>("result");

async function find(before?: string) {
  problem.value = "";
  cards.value = [];
  const asked = before ? of.value : email.value.trim();
  if (!asked) return box.value?.focus();
  try {
    const some = await app.run<SomeAnswers>("ctoup_forms_answers", {
      email: asked,
      view: "answers",
      ...(before ? { before } : {}),
    });
    of.value = asked;
    list.value = before ? [...list.value, ...some.answers] : some.answers;
    next.value = some.next;
    total.value = some.total ?? 0;
    await nextTick();
    if (!before) result.value?.focus();
  } catch (e) {
    problem.value = (e as Error).message || w.failed;
  }
}

async function erase() {
  problem.value = "";
  try {
    const out = await app.run<{ erased: number; cards: string[] }>(
      "ctoup_forms_delete",
      { email: of.value }
    );
    list.value = [];
    next.value = undefined;
    total.value = 0;
    cards.value = out.cards;
    say(w.erased(out.erased));
    await nextTick();
    result.value?.focus();
  } catch (e) {
    const { code, message } = e as { code?: string; message?: string };
    if (code !== "cancelled") problem.value = message || w.failed;
  }
}

onMounted(() => box.value?.focus());
</script>

<template>
  <main class="narrow">
    <header class="bar">
      <office-button look="quiet" :label="w.back" @click="emit('back')"
        >←</office-button
      >
      <h1 class="grow">{{ w.person }}</h1>
    </header>
    <p class="muted">{{ w.personMore }}</p>
    <form class="first" @submit.prevent="find()">
      <office-field
        ref="box"
        v-model="email"
        type="email"
        :label="w.personEmail"
        @keydown.enter="find()"
      />
      <office-button look="primary" @click="find()">{{ w.find }}</office-button>
    </form>
    <p v-if="problem" class="note wrong" role="alert">{{ problem }}</p>
    <template v-if="total !== undefined">
      <h2 ref="result" tabindex="-1">{{ w.answersFrom(total, of) }}</h2>
      <AnswerRow v-for="a in list" :key="a.id" :a :app :w titled />
      <p v-if="next" class="below">
        <office-button @click="find(next)">{{ w.showMore }}</office-button>
      </p>
      <div v-if="total" class="note">
        <p>{{ w.eraseMore(total) }}</p>
        <p class="below">
          <office-button look="delete" @click="erase">{{
            w.erase(total)
          }}</office-button>
        </p>
      </div>
      <div v-if="cards.length" class="note">
        <p>{{ w.cardsLeft(cards.length) }}</p>
        <p class="row wrap below">
          <office-button
            v-for="(url, i) in cards"
            :key="url"
            @click="app.openLink(url).catch(() => {})"
            >{{ w.cardNumber(i + 1) }}</office-button
          >
        </p>
      </div>
    </template>
  </main>
</template>
