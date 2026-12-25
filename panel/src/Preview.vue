<script setup lang="ts">
import { nextTick, useTemplateRef, watch } from "vue";
import "../../page.js";
import type { Answers } from "./service";
import Sheet from "./Sheet.vue";

/** The public page itself, drawn by the service. */
const { page } = defineProps<{ page: string }>();
const emit = defineEmits<{ send: [answers: Answers] }>();
const sheet = useTemplateRef<InstanceType<typeof Sheet>>("sheet");
const box = useTemplateRef<HTMLElement>("box");

function send() {
  const answers: Answers = {};
  for (const el of box.value!.querySelectorAll<HTMLInputElement>(
    "input[name], textarea, select"
  ))
    if (!["checkbox", "radio"].includes(el.type) || el.checked)
      (answers[el.name] ??= []).push(el.value);
  emit("send", answers);
}

function click(e: Event) {
  const target = e.target as HTMLElement;
  if (target.closest("[data-send]")) {
    e.preventDefault();
    send();
  }
  const to = target.closest("a")?.getAttribute("href");
  if (to?.startsWith("#")) {
    e.preventDefault();
    sheet.value?.root?.getElementById(to.slice(1))?.focus();
  }
}

// The frame may not send a form: Enter says nothing there without this.
function key(e: KeyboardEvent) {
  if (e.key === "Enter" && e.target instanceof HTMLInputElement) {
    e.preventDefault();
    send();
  }
}

watch(
  [() => page, box],
  async () => {
    await nextTick();
    if (!box.value) return;
    if (box.value.querySelector("form")) globalThis.formPage(box.value);
    const first = (css: string) => box.value!.querySelector<HTMLElement>(css);
    (first("[autofocus]") ?? first("form :is(input, textarea, select)"))?.focus();
  },
  { flush: "post" }
);
</script>

<template>
  <Sheet ref="sheet">
    <!-- eslint-disable-next-line vue/no-v-html -- the service's own page: it escapes what people wrote -->
    <div ref="box" @click="click" @keydown="key" v-html="page"></div>
  </Sheet>
</template>
