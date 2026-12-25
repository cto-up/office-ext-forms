<script setup lang="ts">
import { computed, onUnmounted, ref } from "vue";
import type { Draft } from "./draft";
import { refusedIn, type Office, type Summary } from "./service";
import type { en } from "./words";

const { app, w, unsaved } = defineProps<{
  app: Office;
  w: typeof en;
  unsaved: Draft[];
}>();
const emit = defineEmits<{ open: [id: string]; make: [] }>();

const forms = ref<Summary[]>();
const state = ref("loading");

const items = computed(() =>
  (forms.value ?? []).map((f) => ({
    id: f.id,
    title: f.title.trim() || w.untitled,
    text: [w.answers(f.answers), refusedIn(f) && w.refused(refusedIn(f))]
      .filter(Boolean)
      .join(" · "),
    note: unsaved.some((d) => d.mine.id === f.id) ? w.notSavedYet : "",
  }))
);

async function load() {
  try {
    forms.value = (
      await app.run<{ forms: Summary[] }>("ctoup_forms_list")
    ).forms;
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
    <section v-if="forms && !forms.length" class="start">
      <h2>{{ w.start }}</h2>
      <p>{{ w.startMore }}</p>
      <office-button look="primary" @click="emit('make')">{{
        w.newForm
      }}</office-button>
    </section>
    <office-list
      v-else
      :label="w.forms"
      pick
      :state="state"
      :items="items"
      @pick="emit('open', $event.detail.id)"
      @retry="again"
    />
  </main>
</template>
