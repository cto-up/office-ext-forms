<script setup lang="ts">
import type { Count } from "./service";

/** How often each choice was picked: a bar, and its numbers in text. */
const { counts } = defineProps<{ counts: Count[] }>();
</script>

<template>
  <ul class="bars">
    <li v-for="(c, i) in counts" :key="i">
      <span class="grow">{{ c.label }}</span>
      <span class="number">{{ c.n }} · {{ c.share }}&nbsp;%</span>
      <span class="bar-of" aria-hidden="true"
        ><span :style="{ width: `${c.share}%` }"></span
      ></span>
    </li>
  </ul>
</template>
