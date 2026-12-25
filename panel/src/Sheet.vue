<script setup lang="ts">
import { inject, onMounted, ref, shallowRef, useTemplateRef, watch, type Ref } from "vue";
import css from "../../page.css?inline";
import editing from "./editing.css?inline";

/**
 * What is inside has the look of the public page and nothing of Office's: its
 * own style, in a shadow root, in the light or dark that Office has.
 */
const dark = inject<Ref<boolean>>("dark", ref(false));
const host = useTemplateRef<HTMLElement>("host");
const root = shallowRef<ShadowRoot>();
let inDark: CSSMediaRule[] = [];

function shade() {
  host.value!.style.colorScheme = dark.value ? "dark" : "light";
  for (const rule of inDark)
    rule.media.mediaText = dark.value ? "all" : "not all";
}

onMounted(() => {
  const inside = host.value!.attachShadow({ mode: "open" });
  const style = document.createElement("style");
  style.textContent = css + editing;
  inside.append(style);
  inDark = [...(style.sheet?.cssRules ?? [])].filter(
    (r): r is CSSMediaRule =>
      "media" in r && (r as CSSMediaRule).media.mediaText.includes("dark")
  );
  shade();
  root.value = inside;
});
watch(dark, shade);
defineExpose({ root });
</script>

<template>
  <div ref="host" class="paper"></div>
  <Teleport v-if="root" :to="root"><slot /></Teleport>
</template>
