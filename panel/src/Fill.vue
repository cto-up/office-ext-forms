<script setup lang="ts">
import { onUnmounted, ref } from "vue";
import Preview from "./Preview.vue";
import { sending } from "./sending";
import type { Office, Tried } from "./service";
import type { en } from "./words";

/** A form for members, answered inside Office, or the way to a public one. */
const { id, app, w, sent: mailed } = defineProps<{
  id: string;
  /** Somebody sent it to them: they come to answer. */
  sent: boolean; 
  app: Office;
  w: typeof en;
}>();
const emit = defineEmits<{ back: []; edit: [] }>();

const form = ref<Tried>();
const sent = ref(false);
const problem = ref("");
const refusal = (e: unknown) => (e as Error).message || w.failed;
const { send: sendIt, pick } = sending(app, id, false);

async function start() {
  problem.value = "";
  form.value = undefined;
  sent.value = false;
  try {
    const f = await app.run<Tried>("ctoup_forms_open", { id, view: "answer" });
    if (f.public && f.edit && !mailed) return emit("edit");
    form.value = f;
  } catch (e) {
    problem.value = refusal(e);
  }
}

async function send(body: FormData) {
  try {
    const t = await sendIt(body);
    sent.value = !!t.sent;
    if (t.sent) app.setUnsaved(false);
    return { html: t.page, done: sent.value };
  } catch (e) {
    throw { sentence: refusal(e) };
  }
}

void start();
onUnmounted(() => app.setUnsaved(false));
</script>

<template>
  <div class="page">
    <header class="bar">
      <office-button look="quiet" :label="w.back" @click="emit('back')">←</office-button>
      <span class="grow"></span>
      <office-button v-if="form?.edit" @click="emit('edit')">{{ w.editForm }}</office-button>
    </header>
    <main class="fill" @input="app.setUnsaved(true)">
      <div v-if="problem" class="start" role="alert">
        <p>{{ problem }}</p>
        <office-button @click="start">{{ w.retry }}</office-button>
      </div>
      <p v-else-if="!form" class="start muted" role="status">{{ w.loading }}</p>
      <div v-else-if="form.public" class="start">
        <h1>{{ form.title }}</h1>
        <p>{{ form.address ? w.outside : w.noAddress }}</p>
        <office-button
          v-if="form.address"
          look="primary"
          @click="app.openLink(form.address).catch(() => {})"
          >{{ w.answerIt }}</office-button
        >
      </div>
      <template v-else>
        <Preview :page="form.page" :send :pick />
        <p v-if="sent" class="below">
          <office-button @click="start">{{ w.sendAnother }}</office-button>
        </p>
      </template>
    </main>
  </div>
</template>
