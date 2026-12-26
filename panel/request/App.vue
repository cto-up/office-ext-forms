<script setup lang="ts">
import type { AppElement, AppOp } from "office-app-sdk";
import { computed, onUnmounted, ref, shallowRef } from "vue";
import { lengthOf, newKey } from "../src/service";
import { MAX_MESSAGE, wordsIn } from "./words";

/** The part of the SDK this panel uses. */
interface Office {
  context: { locale: string };
  elements: Record<string, AppElement>;
  canEdit: boolean;
  apply(ops: AppOp[]): Promise<unknown>;
  onChange(cb: () => void): () => void;
}
interface Message {
  id: string;
  type: "message" | "reply";
  text: string;
  at: string;
  status?: "to_send" | "sent" | "refused";
  reason?: string;
}

const { app } = defineProps<{ app: Office }>();
const { locale } = app.context;
const w = wordsIn(locale);

const elements = shallowRef({ ...app.elements });
const canEdit = ref(app.canEdit);
onUnmounted(
  app.onChange(() => {
    elements.value = { ...app.elements };
    canEdit.value = app.canEdit;
  })
);

const from = computed(() => elements.value.request?.from as string | undefined);
const messages = computed(() =>
  Object.entries(elements.value)
    .filter(([, e]) => e.type === "message" || e.type === "reply")
    .map(([id, e]) => ({ ...e, id }) as unknown as Message)
    .sort((a, b) => (a.at ?? "").localeCompare(b.at ?? "") || a.id.localeCompare(b.id))
);
const dates = new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short" });
const day = (at: string) => (Date.parse(at) ? dates.format(new Date(at)) : "");

const text = ref("");
const busy = ref(false);
const failed = ref(false);
const ready = computed(() => !!text.value.trim() && lengthOf(text.value.trim()) <= MAX_MESSAGE && !busy.value);

async function send() {
  if (!ready.value) return;
  const said = text.value.trim();
  busy.value = true;
  failed.value = false;
  const id = `m-${newKey()}${newKey()}`;
  const at = new Date().toISOString();
  try {
    await app.apply([{ op: "put", id, element: { type: "message", text: said, status: "to_send", at, author: "" } }]);
    text.value = "";
  } catch {
    failed.value = true;
  } finally {
    busy.value = false;
  }
}

async function again(m: Message) {
  await app.apply([{ op: "del", id: m.id }]);
  text.value = text.value.trim() ? `${text.value}\n\n${m.text}` : m.text;
}
</script>

<template>
  <main>
    <p v-if="!from">{{ w.nobody }}</p>
    <template v-else>
      <p>
        <strong>{{ w.follows(from) }}</strong> {{ w.sees }}
      </p>
      <section aria-labelledby="messages">
        <h2 id="messages">{{ w.messages }}</h2>
        <p v-if="!messages.length" class="muted">{{ w.none }}</p>
        <ol v-else aria-live="polite">
          <li v-for="m in messages" :key="m.id" :class="m.type">
            <p class="muted">
              <b>{{ m.type === "reply" ? w.them : w.team }}</b>
              <time v-if="day(m.at)" :datetime="m.at">{{ day(m.at) }}</time>
            </p>
            <p class="text" dir="auto">{{ m.text }}</p>
            <p v-if="m.status === 'refused'" class="wrong">{{ w.reasons[m.reason ?? ""] ?? w.failed }}</p>
            <p v-else-if="m.type === 'message'" class="muted">{{ m.status === "sent" ? w.sent : w.sending }}</p>
            <office-button v-if="m.status === 'refused' && canEdit" @click="again(m)">{{ w.edit }}</office-button>
          </li>
        </ol>
      </section>
      <form v-if="canEdit" @submit.prevent="send">
        <office-field v-model="text" multiline :label="w.write" :max="MAX_MESSAGE" />
        <p v-if="failed" class="wrong" role="alert">{{ w.failed }}</p>
        <office-button look="primary" :disabled="!ready" @click="send">{{ w.send }}</office-button>
      </form>
      <p v-else class="muted">{{ w.readOnly }}</p>
    </template>
  </main>
</template>
