<script setup lang="ts">
import { nextTick, useTemplateRef, watch } from "vue";
import "../../page.js";
import type { AppFile } from "./service";
import Sheet from "./Sheet.vue";

/** The public page itself, drawn by the service. */
const { page, send, pick, begin } = defineProps<{
  page: string;
  send: (answers: FormData) => Promise<{ html: string; done: boolean }>;
  pick: (max: number) => Promise<AppFile[]>;
  /** Somebody asked to type in it: its first question has the focus. */
  begin?: boolean;
}>();
const sheet = useTemplateRef<InstanceType<typeof Sheet>>("sheet");
const box = useTemplateRef<HTMLElement>("box");
let live: ReturnType<typeof formPage>;

function click(e: Event) {
  const target = e.target as HTMLElement;
  if (target.closest("[data-send]")) {
    e.preventDefault();
    void live.send();
  }
  const to = target.closest("a")?.getAttribute("href");
  if (to?.startsWith("#")) {
    e.preventDefault();
    sheet.value?.root?.getElementById(to.slice(1))?.focus();
  }
}

// The frame may not send a form: Enter says nothing there without this.
function key(e: KeyboardEvent) {
  if (e.key === "Enter" && e.target instanceof HTMLInputElement && e.target.type !== "file") {
    e.preventDefault();
    void live.send();
  }
}

watch(
  [() => page, box],
  async () => {
    await nextTick();
    if (!box.value?.querySelector("form")) return;
    live = globalThis.formPage(box.value, { send, pick });
    if (begin) box.value.querySelector<HTMLElement>("form :is(input, textarea, select)")?.focus();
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
