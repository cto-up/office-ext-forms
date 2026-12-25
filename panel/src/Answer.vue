<script setup lang="ts">
import { computed } from "vue";
import { useEditing } from "./context";
import { sourceFrom } from "./conditions";
import type { Choice, Field, Question } from "./service";

/** Where people will answer, as page.html draws it. Nothing in it works here. */
const { q, field } = defineProps<{ q: Question; field?: Field }>();
const { page } = useEditing();

const as = computed(() =>
  field ? sourceFrom({ ...q, label: "-" }, [field])!.as : q.kind
);
const written = (all: Choice[]) => all.filter((c) => c.label.trim());
const choices = computed(() => written(field?.choices ?? q.choices));
const rows = computed(() => written(q.rows));
const steps = computed(() => {
  const low = q.min ?? 1;
  return Array.from({ length: (q.max ?? 5) - low + 1 }, (_, i) => low + i);
});
</script>

<template>
  <div v-if="as !== 'title'" class="answer" inert>
    <template v-if="as === 'choice' || as === 'choices'">
      <span v-for="c in choices" :key="c.key" class="pick"
        ><input :type="as === 'choice' ? 'radio' : 'checkbox'" /><span>{{
          c.label
        }}</span></span
      >
    </template>
    <span v-else-if="as === 'tick'" class="pick"
      ><input type="checkbox" /><span>{{ q.label || field?.label }}</span></span
    >
    <select v-else-if="as === 'list'">
      <option>{{ page.choose }}</option>
    </select>
    <template v-else-if="as === 'scale'">
      <div class="scale">
        <label v-for="n in steps" :key="n"><span>{{ n }}</span></label>
      </div>
      <p v-if="q.low || q.high" class="ends hint">
        <span>{{ q.low }}</span
        ><span>{{ q.high }}</span>
      </p>
    </template>
    <template v-else-if="as === 'ranking'">
      <span v-for="c in choices" :key="c.key" class="rank"
        ><select>
          <option>–</option></select
        ><span>{{ c.label }}</span></span
      >
    </template>
    <template v-else-if="as === 'grid'">
      <div v-for="r in rows" :key="r.key" class="line">
        <p>{{ r.label }}</p>
        <div>
          <label v-for="c in choices" :key="c.key"
            ><span>{{ c.label }}</span></label
          >
        </div>
      </div>
    </template>
    <textarea v-else-if="as === 'long'" rows="3"></textarea>
    <input
      v-else
      :type="['date', 'time', 'file'].includes(as) ? as : 'text'"
      :data-live="as === 'file' || undefined"
    />
  </div>
</template>
