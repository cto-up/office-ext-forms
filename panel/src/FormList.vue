<script setup lang="ts">
import { computed, onUnmounted, ref } from "vue";
import type { Draft } from "./draft";
import { refusedIn, type Listed, type Office, type ToAnswer } from "./service";
import type { en } from "./words";

const { app, w, unsaved } = defineProps<{
  app: Office;
  w: typeof en;
  unsaved: Draft[];
}>();
const emit = defineEmits<{ open: [id: string]; make: []; person: []; answer: [id: string] }>();

const forms = ref<Listed[]>();
const toAnswer = ref<ToAnswer[]>([]);
const state = ref("loading");

const items = computed(() =>
  (forms.value ?? []).map((f) => ({
    id: f.id,
    title: f.title.trim() || w.untitled,
    text: [f.closed && w.isClosed, f.few ? w.few : w.answers(f.answers), refusedIn(f) && w.refused(refusedIn(f))]
      .filter(Boolean)
      .join(" · "),
    note: unsaved.some((d) => d.mine.id === f.id) ? w.notSavedYet : "",
  }))
);

async function load() {
  try {
    const all = await app.run<{ forms: Listed[]; toAnswer: ToAnswer[] }>("ctoup_forms_list");
    forms.value = all.forms;
    toAnswer.value = all.toAnswer;
    state.value = "";
  } catch {
    if (!forms.value) state.value = "failed";
  }
}

function again() {
  state.value = "loading";
  void load();
}

void load();
onUnmounted(app.onRefresh(load));
</script>

<template>
  <main class="narrow">
    <header class="bar">
      <h1>{{ w.forms }}</h1>
      <office-button v-if="forms?.length" look="primary" @click="emit('make')">{{
        w.newForm
      }}</office-button>
    </header>
    <section v-if="toAnswer.length" class="to-answer">
      <h2>{{ w.toAnswer }}</h2>
      <office-list
        :label="w.toAnswer"
        pick
        :items="toAnswer"
        @pick="emit('answer', $event.detail.id)"
      />
    </section>
    <section v-if="forms && !forms.length" class="start">
      <h2>{{ w.start }}</h2>
      <p>{{ w.startMore }}</p>
      <office-button look="primary" @click="emit('make')">{{
        w.newForm
      }}</office-button>
    </section>
    <h2 v-if="toAnswer.length && forms?.length">{{ w.yours }}</h2>
    <office-list
      v-if="!forms || forms.length"
      :label="w.forms"
      pick
      :state="state"
      :items="items"
      @pick="emit('open', $event.detail.id)"
      @retry="again"
    />
    <p v-if="forms?.length" class="below">
      <office-button look="quiet" @click="emit('person')">{{
        w.person
      }}</office-button>
    </p>
  </main>
</template>
