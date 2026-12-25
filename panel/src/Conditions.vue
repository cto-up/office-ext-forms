<script setup lang="ts">
import { computed } from "vue";
import { optionsOf, rulesOf, sourcesFor, type Op, type Source } from "./conditions";
import { useEditing } from "./context";
import type { Condition, Question, Rule } from "./service";

/** When a question is asked: what was answered to those before it. */
const { q } = defineProps<{ q: Question }>();
const show = defineModel<Condition | null>({ required: true });
const editing = useEditing();
const { w, limits } = editing;

const sources = computed(() => sourcesFor(q, editing.questions, editing.fields));
const sourceOf = (r: Rule) => sources.value.find((s) => s.id === r.question);
const full = computed(() => (show.value?.rules.length ?? 0) >= limits.rules);

/** A rule on the nearest question whose answers can be picked, or the nearest. */
function begin(id?: string): Rule {
  const all = sources.value;
  const s = id
    ? all.find((o) => o.id === id)!
    : ([...all].reverse().find((o) => optionsOf(o, w).length) ?? all.at(-1)!);
  return compare(s, rulesOf(s)[0]);
}

function compare(s: Source, op: Op, value = ""): Rule {
  const first = optionsOf(s, w)[0]?.key ?? "";
  return { question: s.id, op, value: op === "empty" ? "" : value || first };
}

const set = (rules: Rule[], any = !!show.value?.any) =>
  (show.value = rules.length ? { any, rules } : null);
const change = (i: number, r: Partial<Rule>) =>
  set(show.value!.rules.map((o, n) => (n === i ? { ...o, ...r } : o)));
const add = () => set([...(show.value?.rules ?? []), begin()]);
const valueOf = (e: Event) => (e.target as HTMLInputElement).value;
</script>

<template>
  <button v-if="!show" type="button" class="tool" @click="add">
    {{ w.showWhen }}
  </button>
  <fieldset v-else class="conditions">
    <legend>{{ w.shownWhen }}</legend>
    <select
      v-if="show.rules.length > 1"
      :aria-label="w.allOrAny"
      :value="show.any ? 'any' : 'all'"
      @change="set(show.rules, valueOf($event) === 'any')"
    >
      <option value="all">{{ w.allOf }}</option>
      <option value="any">{{ w.anyOf }}</option>
    </select>
    <div v-for="(r, i) in show.rules" :key="i" class="rule">
      <select
        :aria-label="w.conditionQuestion(i + 1)"
        :value="r.question"
        @change="change(i, begin(valueOf($event)))"
      >
        <option v-if="!sourceOf(r)" :value="r.question">{{ w.notBefore }}</option>
        <option v-for="s in sources" :key="s.id" :value="s.id">{{ s.name }}</option>
      </select>
      <template v-if="sourceOf(r)">
        <select
          :aria-label="w.conditionOp(i + 1)"
          :value="r.op"
          @change="change(i, compare(sourceOf(r)!, valueOf($event) as Op, r.value))"
        >
          <option v-for="op in rulesOf(sourceOf(r)!)" :key="op" :value="op">
            {{ w.ops[op] }}
          </option>
        </select>
        <template v-if="r.op !== 'empty'">
          <select
            v-if="optionsOf(sourceOf(r)!, w).length"
            :aria-label="w.conditionValue(i + 1)"
            :value="r.value"
            @change="change(i, { value: valueOf($event) })"
          >
            <option
              v-if="!optionsOf(sourceOf(r)!, w).some((o) => o.key === r.value)"
              :value="r.value"
            >
              {{ w.choiceGone }}
            </option>
            <option v-for="o in optionsOf(sourceOf(r)!, w)" :key="o.key" :value="o.key">
              {{ o.label }}
            </option>
          </select>
          <input
            v-else
            :type="['date', 'time'].includes(sourceOf(r)!.as) ? sourceOf(r)!.as : 'text'"
            :aria-label="w.conditionValue(i + 1)"
            :value="r.value"
            @input="change(i, { value: valueOf($event) })"
          />
        </template>
      </template>
      <button
        type="button"
        class="tool icon"
        :aria-label="w.removeCondition(i + 1)"
        @click="set(show.rules.filter((_, n) => n !== i))"
      >
        ×
      </button>
    </div>
    <button type="button" class="tool" :disabled="full" @click="add">
      + {{ w.addCondition }}
    </button>
    <p v-if="full" class="hint">{{ w.conditionsFull(limits.rules) }}</p>
  </fieldset>
</template>
