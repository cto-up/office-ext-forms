<script setup lang="ts">
import { computed, ref } from "vue";
import Answer from "./Answer.vue";
import Choices from "./Choices.vue";
import { said, sourcesFor } from "./conditions";
import Conditions from "./Conditions.vue";
import { useEditing } from "./context";
import { KINDS, type Kind, type Question } from "./service";
import Words from "./Words.vue";

/** A question as people see it and, when it is open, what may be changed in it. */
const { q, open, known, first, last, proposed } = defineProps<{
  q: Question;
  open: boolean;
  /** It was asked already in answers that came. */
  known: boolean;
  first: boolean;
  last: boolean;
  proposed: boolean;
}>();
const emit = defineEmits<{
  label: [label: string];
  kind: [kind: Kind, field: string];
  next: [];
  remove: [];
  move: [by: -1 | 1];
  grab: [e: PointerEvent];
}>();

const editing = useEditing();
const { w, page, limits } = editing;
/** What is asked before it is done, once answers came. */
const asking = ref<{ sentence: string; yes: string; act: () => void }>();

const field = computed(() =>
  q.kind === "field"
    ? editing.fields.find((f) => f.key === q.field)
    : undefined
);
const gone = computed(() => q.kind === "field" && !field.value);
const name = computed(() => q.label || field.value?.label || q.fieldLabel);
const lists = computed(() =>
  ["choice", "choices", "list", "ranking", "grid"].includes(q.kind)
);
const sources = computed(() => sourcesFor(q, editing.questions, editing.fields));
/** Its condition in words, "" when one of its parts is gone. */
const condition = computed(() =>
  q.show && !q.reply ? (said(q.show, sources.value, w) ?? "") : undefined
);
const room = computed(() =>
  Math.max(
    1,
    limits.files -
      editing.questions.reduce(
        (sum, o) => sum + (o.kind === "file" && o.id !== q.id ? (o.max ?? 1) : 0),
        0
      )
  )
);
const missing = computed(
  () =>
    lists.value &&
    (!q.choices.some((c) => c.label.trim()) ||
      (q.kind === "grid" && !q.rows.some((r) => r.label.trim())))
);
const fill = (sentence: string, ...values: (number | string | null)[]) =>
  values.reduce<string>((s, n) => s.replace(/%[ds]/, String(n)), sentence);
/** What the page says of the answers it takes. */
const hint = computed(() => {
  switch (q.kind) {
    case "choices":
      return q.max ? fill(page.most, q.max) : page.list;
    case "number":
      if (q.min !== null && q.max !== null)
        return fill(page.between, q.min, q.max);
      if (q.min !== null) return fill(page.atLeast, q.min);
      return q.max !== null ? fill(page.atMost, q.max) : page.number;
    case "ranking":
      return page.ranking;
    case "grid":
      return page.grid;
    case "file": {
      const kinds = q.accept.map((k) => editing.fileKinds[k]).join(", ");
      return (q.max ?? 1) === 1
        ? fill(page.oneFile, limits.fileMegabytes, kinds)
        : fill(page.manyFiles, q.max, limits.fileMegabytes, kinds);
    }
  }
  return "";
});
const kind = computed(() => (q.kind === "field" ? `field:${q.field}` : q.kind));

function pickKind(e: Event) {
  const select = e.target as HTMLSelectElement;
  const [to, key = ""] = select.value.split(":") as [Kind, string?];
  const act = () => emit("kind", to, key);
  if (!known) return act();
  select.value = kind.value;
  const label =
    to === "field"
      ? editing.fields.find((f) => f.key === key)!.label
      : w.kinds[to];
  asking.value = {
    sentence: w.kindAnswered(editing.answers, label),
    yes: w.change,
    act,
  };
}

function remove() {
  if (!known) return emit("remove");
  asking.value = {
    sentence: w.removeAnswered(editing.answers),
    yes: w.remove,
    act: () => emit("remove"),
  };
}

function yes() {
  asking.value!.act();
  asking.value = undefined;
}

function bound(at: "min" | "max", e: Event) {
  const { value } = e.target as HTMLInputElement;
  q[at] = value === "" ? null : Number(value);
}
</script>

<template>
  <div
    :class="[q.kind === 'title' ? 'part' : 'question', { open, gone, board: field }]"
    role="group"
    :aria-label="name || w.question"
  >
    <span
      class="handle"
      :title="w.drag"
      aria-hidden="true"
      @pointerdown="emit('grab', $event)"
      >⠿</span
    >
    <Words
      :model-value="q.label"
      :look="q.kind === 'title' ? 'part-title' : 'label'"
      :name="w.question"
      :placeholder="
        field?.label ||
        q.fieldLabel ||
        (q.kind === 'title' ? w.partPlaceholder : w.questionPlaceholder)
      "
      :max="limits.label"
      @update:model-value="emit('label', $event)"
      @enter="emit('next')"
    />
    <p v-if="!open && !q.required && !q.reply && q.kind !== 'title'" class="optional">
      ({{ page.optional }})
    </p>
    <Words
      v-if="open || q.help"
      v-model="q.help"
      look="help"
      multiline
      :name="w.help"
      :placeholder="w.helpPlaceholder"
      :max="limits.help"
    />
    <p v-if="hint && !open" class="hint">{{ hint }}</p>
    <p v-if="gone" class="error">{{ w.boardGone(q.fieldLabel) }}</p>
    <p v-else-if="missing && !open" class="error">{{ w.choicesMissing }}</p>
    <p v-if="condition === ''" class="error">{{ w.conditionBroken }}</p>
    <p v-else-if="condition && !open" class="condition">{{ w.shownWhen }} {{ condition }}</p>

    <template v-if="open && lists">
      <template v-if="q.kind === 'grid'">
        <h3>{{ w.lines }}</h3>
        <Choices
          v-model="q.rows"
          :most="limits.rows"
          :name-of="w.line"
          :add="w.addLine"
        />
        <h3>{{ w.columns }}</h3>
      </template>
      <Choices
        v-model="q.choices"
        :most="q.kind === 'grid' ? limits.columns : limits.choices"
        :name-of="w.choice"
        :add="q.kind === 'grid' ? w.addColumn : w.addChoice"
        :mark="
          q.kind === 'choice'
            ? 'radio'
            : q.kind === 'choices'
              ? 'checkbox'
              : undefined
        "
      />
      <p class="hint">{{ w.choicesHint }}</p>
    </template>
    <Answer v-else-if="!gone" :q :field />

    <div v-if="open" class="more">
      <div v-if="q.kind === 'number'" class="fields">
        <label v-for="at in ['min', 'max'] as const" :key="at"
          >{{ at === "min" ? w.numberFrom : w.numberTo
          }}<input
            type="number"
            step="any"
            :value="q[at]"
            :placeholder="w.anyNumber"
            @change="bound(at, $event)"
        /></label>
      </div>
      <div v-else-if="q.kind === 'scale'" class="fields">
        <label
          >{{ w.from
          }}<select :value="q.min ?? 1" @change="bound('min', $event)">
            <option>0</option>
            <option>1</option>
          </select></label
        >
        <label
          >{{ w.to
          }}<select :value="q.max ?? 5" @change="bound('max', $event)">
            <option v-for="n in limits.scale - 1" :key="n">{{ n + 1 }}</option>
          </select></label
        >
        <div v-for="end in ['low', 'high'] as const" :key="end" class="wide">
          <span aria-hidden="true">{{ end === "low" ? w.low : w.high }}</span>
          <Words
            v-model="q[end]"
            look="box"
            :name="end === 'low' ? w.low : w.high"
            :max="limits.end"
          />
        </div>
      </div>
      <div v-else-if="q.kind === 'choices'" class="fields">
        <label
          >{{ w.most
          }}<select :value="q.max ?? ''" @change="bound('max', $event)">
            <option value="">{{ w.anyNumber }}</option>
            <option v-for="n in Math.max(q.choices.length, q.max ?? 0)" :key="n">
              {{ n }}
            </option>
          </select></label
        >
      </div>
      <div v-else-if="q.kind === 'file'" class="fields">
        <fieldset>
          <legend>{{ w.takes }}</legend>
          <label v-for="(label, k) in editing.fileKinds" :key="k" class="tick"
            ><input
              v-model="q.accept"
              type="checkbox"
              :value="k"
              :disabled="q.accept.length === 1 && q.accept[0] === k"
            />{{ label }}</label
          >
        </fieldset>
        <label
          >{{ w.most
          }}<select :value="q.max ?? 1" @change="bound('max', $event)">
            <option v-for="n in Math.max(room, q.max ?? 1)" :key="n">{{ n }}</option>
          </select></label
        >
      </div>
      <p v-else-if="field" class="hint">{{ w.boardHint }}</p>
      <template v-else-if="q.kind === 'email'">
        <label class="tick"
          ><input v-model="q.reply" type="checkbox" />{{ w.reply }}</label
        >
        <p v-if="q.reply" class="hint">{{ w.replyHint }}</p>
      </template>
      <Conditions v-if="!q.reply && (q.show || sources.length)" v-model="q.show" :q />
    </div>

    <div v-if="open || proposed" class="tools">
      <span v-if="proposed" aria-hidden="true">{{ w.proposed }}</span>
      <select
        class="kind"
        :value="kind"
        :aria-label="proposed ? `${w.proposed}: ${w.kind}` : w.kind"
        @change="pickKind"
      >
        <option v-for="k in KINDS" :key="k" :value="k">{{ w.kinds[k] }}</option>
        <optgroup v-if="editing.fields.length || gone" :label="w.board">
          <option v-if="gone" :value="kind">{{ q.fieldLabel }}</option>
          <option
            v-for="f in editing.fields"
            :key="f.key"
            :value="`field:${f.key}`"
            :disabled="f.key !== q.field && editing.asked.has(f.key)"
          >
            {{ f.label }}
          </option>
        </optgroup>
      </select>
      <template v-if="open">
        <label v-if="q.kind !== 'title' && !(q.kind === 'email' && q.reply)" class="tick"
          ><input v-model="q.required" type="checkbox" />{{ w.required }}</label
        >
        <span class="end">
          <button
            type="button"
            class="tool icon"
            data-move="-1"
            :aria-label="w.up"
            :aria-disabled="first"
            @click="first || emit('move', -1)"
          >
            ↑
          </button>
          <button
            type="button"
            class="tool icon"
            data-move="1"
            :aria-label="w.down"
            :aria-disabled="last"
            @click="last || emit('move', 1)"
          >
            ↓
          </button>
          <button type="button" class="tool delete" @click="remove">
            {{ w.remove }}
          </button>
        </span>
      </template>
    </div>
    <div v-if="asking" class="asking" role="alert">
      <p>{{ asking.sentence }}</p>
      <button type="button" class="tool delete" @click="yes">
        {{ asking.yes }}
      </button>
      <button type="button" class="tool" @click="asking = undefined">
        {{ w.keep }}
      </button>
    </div>
  </div>
</template>
