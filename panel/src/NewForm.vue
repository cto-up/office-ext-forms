<script setup lang="ts">
import { inject, ref } from "vue";
import { guess } from "./guess";
import { blank, newKey, question, type Form } from "./service";
import { STARTERS, startWith } from "./starters";
import type { en } from "./words";

const { w, lang } = defineProps<{ w: typeof en; lang: 0 | 1 }>();
const emit = defineEmits<{ back: []; start: [form: Form] }>();
const yesNo = inject<string[]>("yesNo")!;
const first = ref("");

function type() {
  const label = first.value.trim();
  const kind = guess(label);
  emit(
    "start",
    blank({
      questions: [
        question({
          label,
          kind,
          reply: kind === "email",
          choices:
            kind === "choice"
              ? yesNo.map((label) => ({ key: newKey(), label }))
              : [],
        }),
      ],
    })
  );
}
</script>

<template>
  <main class="narrow">
    <header class="bar">
      <office-button look="quiet" :label="w.back" @click="emit('back')"
        >←</office-button
      >
      <h1 class="grow">{{ w.newForm }}</h1>
    </header>
    <div class="first">
      <office-field
        :label="w.first"
        :placeholder="w.firstExample"
        :value="first"
        @input="first = $event.target.value"
        @keydown.enter="$event.isComposing || type()"
      />
      <office-button look="primary" @click="type">{{ w.begin }}</office-button>
    </div>
    <h2>{{ w.startFrom }}</h2>
    <ul class="starters">
      <li v-for="s in STARTERS" :key="s.key">
        <button type="button" @click="emit('start', startWith(s, lang))">
          <b>{{ s.name[lang] }}</b>
          <span class="muted">{{ s.about[lang] }}</span>
        </button>
      </li>
    </ul>
  </main>
</template>
