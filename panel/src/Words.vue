<script setup lang="ts">
import { computed, useId } from "vue";
import { useEditing } from "./context";
import { lengthOf } from "./service";

/** A text of the form, typed where people will read it. */
const { max, look, multiline = false } = defineProps<{
  name: string;
  max: number;
  look: string;
  placeholder?: string;
  multiline?: boolean;
}>();
const text = defineModel<string>({ required: true });
const emit = defineEmits<{ enter: []; lines: [lines: string[]]; erase: [] }>();
const { w } = useEditing();
const id = useId();
const over = computed(() => lengthOf(text.value) - max);

function input(e: Event) {
  const box = e.target as HTMLTextAreaElement;
  const typed = multiline ? box.value : box.value.replace(/\s*\n\s*/g, " ");
  if (box.value !== typed) box.value = typed;
  text.value = typed;
}

function key(e: KeyboardEvent) {
  if (e.isComposing || multiline) return;
  if (e.key === "Enter") {
    e.preventDefault();
    emit("enter");
  } else if (e.key === "Backspace" && !text.value) {
    e.preventDefault();
    emit("erase");
  }
}

function paste(e: ClipboardEvent) {
  const lines = (e.clipboardData?.getData("text/plain") ?? "")
    .split(/\r?\n/)
    .map((l) => l.replace(/^\s*[-•*]\s+/, "").trim())
    .filter(Boolean);
  if (look !== "choice" || lines.length < 2) return;
  e.preventDefault();
  emit("lines", lines);
}
</script>

<template>
  <span class="words" :class="look" :data-text="text || placeholder"
    ><textarea
      rows="1"
      :value="text"
      :aria-label="name"
      :placeholder="placeholder"
      :aria-invalid="over > 0 || undefined"
      :aria-describedby="over > 0 ? id : undefined"
      @input="input"
      @keydown="key"
      @paste="paste"
    ></textarea>
    <span v-if="over > 0" :id="id" class="error" role="status">{{
      w.overOf(over, max)
    }}</span></span
  >
</template>
