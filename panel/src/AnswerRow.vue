<script setup lang="ts">
import { computed } from "vue";
import type { Answered, Office } from "./service";
import type { en } from "./words";

/** One answer: who and when, and what they said once it is open. */
const { a, app, w, titled } = defineProps<{
  a: Answered;
  app: Office;
  w: typeof en;
  /** All are of one person: the form is its name. */
  titled?: boolean;
}>();

const when = computed(() =>
  new Intl.DateTimeFormat(app.context.locale, {
    dateStyle: "medium",
    timeStyle: "short",
  }).format(new Date(a.at!))
);
const state = computed(() =>
  a.card?.gone ? w.cardGone : a.card?.state
);
</script>

<template>
  <details class="answer">
    <summary>
      <b class="grow">{{
        titled ? a.form.title || w.untitled : a.quoted.name || a.quoted.email || (a.at ? w.aMember : w.anAnswer)
      }}</b>
      <span v-if="state" class="state-of" :class="{ done: a.card?.done }">{{
        state
      }}</span>
      <time v-if="a.at" class="muted" :datetime="a.at">{{ when }}</time>
    </summary>
    <p v-if="a.quoted.name && a.quoted.email" class="muted">{{ a.quoted.email }}</p>
    <dl>
      <template v-for="(v, i) in a.quoted.values" :key="i">
        <dt>{{ v.label }}</dt>
        <dd>{{ v.text }}</dd>
      </template>
    </dl>
    <p v-if="!a.quoted.values.length" class="muted">{{ w.saidNothing }}</p>
    <office-button
      v-if="a.card && !a.card.gone"
      @click="app.openLink(a.card.url).catch(() => {})"
      >{{ w.openCard }}</office-button
    >
  </details>
</template>
