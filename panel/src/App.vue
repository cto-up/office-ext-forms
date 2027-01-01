<script setup lang="ts">
import type { OfficeToast } from "office-ext-sdk/parts";
import { computed, onUnmounted, provide, ref, shallowReactive, useTemplateRef, watch } from "vue";
import { draftOf, type Draft } from "./draft";
import Fill from "./Fill.vue";
import FormList from "./FormList.vue";
import FormPage from "./FormPage.vue";
import NewForm from "./NewForm.vue";
import Person from "./Person.vue";
import type { Form, Office, OpenForm } from "./service";
import { isFrench, wordsIn } from "./words";

const { app } = defineProps<{ app: Office }>();
const w = wordsIn(app.context.locale);
const lang = isFrench(app.context.locale) ? 1 : 0;
const NEW = "new";
const PERSON = "person";
const ANSWER = "answer";

const at = ref(app.context.page?.path ?? "");
/** The form of the address, and what of it is shown. */
const id = computed(() => at.value.split("/")[0]);
const sent = computed(() => at.value.split("/")[2] === "sent");
const part = computed(() => at.value.split("/")[1] ?? "");
/** The forms that are open, and those left before all was saved. */
const drafts = shallowReactive(new Set<Draft>());
const here = ref<Draft>();
const fresh = ref(false);
const failed = ref("");
const toast = useTemplateRef<OfficeToast>("toast");
const unsaved = computed(() => [...drafts].filter((d) => d.dirty));

function go(path: string) {
  at.value = path;
  app.navigate(path);
}

function forget(d: Draft) {
  d.end();
  drafts.delete(d);
  if (here.value === d) here.value = undefined;
}

/** Leaves the form that is open: what is not saved is, meanwhile. */
function leave() {
  const d = here.value;
  here.value = undefined;
  if (!d) return;
  if (d.dirty) void d.save();
  else forget(d);
}

async function ask(form: string, start?: Form) {
  failed.value = "";
  try {
    const o = await app.run<OpenForm>("ctoup_forms_open", form ? { id: form } : {});
    if (id.value !== (form || NEW)) return;
    const d = draftOf(app, o, start) as Draft;
    drafts.add(d);
    fresh.value = !!start;
    here.value = d;
  } catch (e) {
    failed.value = (e as Error).message || w.failed;
  }
}

let begun: Form | undefined;
function start(form: Form) {
  begun = form;
  void ask("", form);
}

const load = () => (at.value === NEW ? begun && start(begun) : ask(id.value));

function last() {
  if (here.value) forget(here.value);
  void load();
}

watch(
  id,
  (form) => {
    if (here.value && here.value.mine.id === form) return;
    leave();
    begun = undefined;
    failed.value = "";
    if (!form || form === NEW || form === PERSON || form === ANSWER) return;
    const known = [...drafts].find((d) => d.mine.id === form);
    fresh.value = false;
    if (known) here.value = known;
    else void ask(form);
  },
  { immediate: true }
);
// A new form has its place in the address once the service has it.
watch(
  () => here.value?.mine.id,
  (now, was) => {
    if (now && !was && at.value === NEW) go(now);
  }
);
watch(unsaved, (some) => {
  app.setUnsaved(some.length > 0);
  for (const d of drafts) if (d !== here.value && !d.dirty) forget(d);
});

const dark = ref(app.context.theme.dark);
onUnmounted(app.onTheme((t) => (dark.value = t.dark)));
/** With whom the conversation is where /form was typed. */
const chat = ref(app.context.chat?.to);
onUnmounted(
  app.onNavigate((path, from) => {
    at.value = path;
    chat.value = from?.chat?.to;
  })
);
provide("dark", dark);
provide("yesNo", lang ? ["Oui", "Non"] : ["Yes", "No"]);
provide("say", (sentence: string, undo?: () => void) =>
  toast.value?.show(sentence, undo)
);
</script>

<template>
  <FormList v-if="!at" :app :w :unsaved @open="go" @make="go(NEW)" @person="go(PERSON)" @answer="go(`${ANSWER}/${$event}`)" />
  <Fill
    v-else-if="id === ANSWER"
    :id="part"
    :key="part"
    :sent
    :app
    :w
    @back="go('')"
    @edit="go(part)"
  />
  <Person v-else-if="at === PERSON" :app :w @back="go('')" />
  <FormPage
    v-else-if="here"
    :key="here.key"
    :draft="here"
    :app
    :w
    :fresh
    :part
    :chat
    @part="go($event ? `${here.mine.id}/${$event}` : here.mine.id)"
    @back="go('')"
    @last="last"
    @deleted="
      forget(here);
      go('');
    "
  />
  <div v-else-if="failed" class="start" role="alert">
    <p>{{ failed }}</p>
    <div class="row">
      <office-button @click="load">{{ w.retry }}</office-button>
      <office-button look="quiet" @click="go('')">{{ w.back }}</office-button>
    </div>
  </div>
  <NewForm v-else-if="at === NEW" :w :lang @back="go('')" @start="start" />
  <p v-else class="start muted" role="status">{{ w.loading }}</p>
  <office-toast ref="toast" />
</template>
