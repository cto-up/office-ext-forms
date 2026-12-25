<script setup lang="ts">
import { nextTick, useTemplateRef } from "vue";
import { useEditing } from "./context";
import { newKey, type Choice } from "./service";
import Words from "./Words.vue";

/** The choices of a question, or the lines of a grid, one under the other. */
const { most, nameOf } = defineProps<{
  most: number;
  nameOf: (n: number) => string;
  add: string;
  mark?: "radio" | "checkbox";
}>();
const all = defineModel<Choice[]>({ required: true });
const { w, limits } = useEditing();
const list = useTemplateRef<HTMLElement>("list");

async function focus(i: number) {
  await nextTick();
  list.value?.querySelectorAll("textarea")[i]?.focus();
}

function addAt(i: number, labels: string[], instead = false) {
  const room = most - all.value.length + (instead ? 1 : 0);
  // Over the limit, they are all put there: the service says how many to remove.
  if (room < 1) return;
  const more = labels.map((label) => ({ key: newKey(), label }));
  if (instead) more[0].key = all.value[i].key;
  const next = [...all.value];
  next.splice(i, instead ? 1 : 0, ...more);
  all.value = next;
  void focus(i + more.length - 1);
}

function set(i: number, label: string) {
  all.value = all.value.map((c, n) => (n === i ? { ...c, label } : c));
}

function remove(i: number) {
  all.value = all.value.filter((_, n) => n !== i);
  void focus(Math.max(0, i - 1));
}

const pasted = (i: number, lines: string[]) =>
  addAt(all.value[i].label ? i + 1 : i, lines, !all.value[i].label);
</script>

<template>
  <div ref="list">
    <div v-for="(c, i) in all" :key="c.key" class="choice-row">
      <input v-if="mark" :type="mark" inert aria-hidden="true" />
      <Words
        :model-value="c.label"
        look="choice"
        :name="nameOf(i + 1)"
        :placeholder="nameOf(i + 1)"
        :max="limits.choice"
        @update:model-value="set(i, $event)"
        @enter="addAt(i + 1, [''])"
        @lines="pasted(i, $event)"
        @erase="remove(i)"
      />
      <button
        type="button"
        class="tool icon"
        :aria-label="w.removeChoice(c.label || nameOf(i + 1))"
        @click="remove(i)"
      >
        ✕
      </button>
    </div>
    <button
      v-if="all.length < most"
      type="button"
      class="tool"
      @click="addAt(all.length, [''])"
    >
      + {{ add }}
    </button>
    <p v-if="all.length > most" class="error" role="status">
      {{ w.overOf(all.length - most, most) }}
    </p>
  </div>
</template>
