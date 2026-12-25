<script setup lang="ts">
import { computed, inject, nextTick, onUnmounted, ref, useTemplateRef, watch } from "vue";
import Preview from "./Preview.vue";
import {
  refusedIn,
  type Answers,
  type Field,
  type Form,
  type Office,
  type OpenForm,
  type Reason,
  type TestCard,
  type Tried,
} from "./service";
import type { en } from "./words";

const { id, app, w, drafts } = defineProps<{
  id: string;
  app: Office;
  w: typeof en;
  drafts: Map<string, Form>;
}>();
const emit = defineEmits<{ back: [] }>();
const say = inject<(sentence: string) => void>("say", () => {});

const open = ref<OpenForm>();
const form = ref<Form>();
/** The form as the service has it, to tell what is not saved. */
const kept = ref("");
const page = ref("");
const card = ref<TestCard>();
const busy = ref<"" | "save" | "try">("");
const problem = ref("");
const loadFailed = ref("");
const untitled = ref(false);
const tried = ref(false);
const preview = useTemplateRef<InstanceType<typeof Preview>>("preview");
const title = useTemplateRef<HTMLElement>("title");
const address = useTemplateRef<HTMLInputElement>("address");
const result = useTemplateRef<HTMLElement>("result");

const dirty = computed(
  () => !!form.value && JSON.stringify(form.value) !== kept.value
);
const isNew = computed(() => !form.value?.id);
const fieldOf = (key: string) => open.value?.fields.find((f) => f.key === key);
const free = computed(() =>
  (open.value?.fields ?? []).filter(
    (f) => !form.value?.questions.some((q) => q.key === f.key)
  )
);
const full = computed(
  () => (form.value?.questions.length ?? 0) >= (open.value?.limits.questions ?? 0)
);
const refused = computed(() => (open.value ? refusedIn(open.value.counts) : 0));
const reasons = computed(() =>
  Object.entries(open.value?.counts.refused ?? {}).map(([why, n]) =>
    w.reasons[why as Reason](n)
  )
);
/** In characters, as the service counts. */
const count = (s: string) => [...s].length;
const sentence = (e: unknown) => (e instanceof Error ? e.message : String(e));

function take(o: OpenForm, mine?: Form) {
  open.value = o;
  kept.value = JSON.stringify(o.form);
  form.value = mine ?? JSON.parse(kept.value);
  page.value = o.page;
}

async function load() {
  loadFailed.value = "";
  try {
    const o = await app.run<OpenForm>("ctoup_forms_open", id ? { id } : {});
    take(o, drafts.get(id));
    await nextTick();
    if (!id && !form.value?.title) title.value?.focus();
  } catch (e) {
    loadFailed.value = sentence(e) || w.failed;
  }
}

/** What changed elsewhere, around what they are typing. */
async function refresh() {
  if (!form.value?.id || busy.value) return;
  const o = await app
    .run<OpenForm>("ctoup_forms_open", { id: form.value.id })
    .catch(() => undefined);
  if (!o || !open.value || busy.value) return;
  if (dirty.value || tried.value || preview.value?.typed()) {
    open.value.counts = o.counts;
    open.value.fields = o.fields;
  } else take(o);
}

function discard() {
  drafts.delete(id);
  problem.value = "";
  form.value = undefined;
  void load();
}

/** Says whether the form is saved, with what was typed meanwhile kept. */
async function save(): Promise<boolean> {
  if (!form.value) return false;
  untitled.value = !form.value.title.trim();
  if (untitled.value) {
    title.value?.focus();
    return false;
  }
  const first = isNew.value;
  const sent = JSON.stringify(form.value);
  busy.value = "save";
  problem.value = "";
  try {
    const o = await app.run<OpenForm>("ctoup_forms_save", { form: sent });
    const more = JSON.stringify(form.value) !== sent;
    const { id: made, version } = o.form;
    take(o, more ? { ...form.value, id: made, version } : undefined);
    say(first ? w.savedFirst : w.saved);
    return true;
  } catch (e) {
    problem.value = sentence(e);
    return false;
  } finally {
    busy.value = "";
  }
}

async function send(answers: Answers) {
  if (busy.value || (dirty.value && !(await save())) || !form.value) return;
  busy.value = "try";
  problem.value = "";
  try {
    const t = await app.run<Tried>("ctoup_forms_try", {
      id: form.value.id,
      answers: JSON.stringify(answers),
    });
    page.value = t.page;
    card.value = t.card;
    tried.value = !!t.card;
    await nextTick();
    if (t.card) result.value?.focus();
    else preview.value?.focusWrong();
  } catch (e) {
    problem.value = sentence(e);
  } finally {
    busy.value = "";
  }
}

async function startAgain() {
  tried.value = false;
  card.value = undefined;
  page.value = open.value!.page;
  await nextTick();
  preview.value?.reset();
  preview.value?.focusFirst();
}

async function tryIt() {
  if (tried.value) return startAgain();
  preview.value?.focusFirst();
}

async function deleteCard() {
  try {
    await app.run("ctoup_forms_delete_test", { card: card.value!.id });
    card.value = undefined;
    say(w.cardDeleted);
  } catch (e) {
    if ((e as { code?: string }).code !== "cancelled") problem.value = sentence(e);
  }
}

async function deleteForm() {
  try {
    await app.run("ctoup_forms_delete", { id: form.value!.id });
    drafts.delete(id);
    form.value = undefined;
    say(w.deleted);
    emit("back");
  } catch (e) {
    if ((e as { code?: string }).code !== "cancelled") problem.value = sentence(e);
  }
}

function copy() {
  address.value?.focus();
  address.value?.select();
  say(document.execCommand("copy") ? w.copied : w.copyByHand);
}

function add({ key, label }: Field) {
  form.value?.questions.push({ key, label, required: false });
}

function move(i: number, by: number) {
  const { questions } = form.value!;
  questions.splice(i + by, 0, ...questions.splice(i, 1));
}

watch(
  [form, dirty],
  () => {
    if (dirty.value && form.value) drafts.set(id, form.value);
    else drafts.delete(id);
  },
  { deep: true }
);
void load();
onUnmounted(app.onRefresh(refresh));
</script>

<template>
  <div class="page">
    <header class="bar">
      <office-button look="quiet" @click="emit('back')"
        >← {{ w.back }}</office-button
      >
      <template v-if="form">
        <span class="muted grow" role="status">{{
          busy === "save" ? w.saving : dirty ? w.notSaved : isNew ? "" : w.saved
        }}</span>
        <office-menu
          v-if="!isNew"
          :label="w.more"
          :items="[{ id: 'delete', label: w.delete, look: 'delete' }]"
          @pick="deleteForm"
        />
        <office-button
          look="primary"
          :disabled="!!busy || !dirty"
          @click="save"
          >{{ w.save }}</office-button
        >
      </template>
    </header>
    <div v-if="loadFailed" class="start" role="alert">
      <p>{{ loadFailed }}</p>
      <office-button @click="load">{{ w.retry }}</office-button>
    </div>
    <p v-else-if="!form || !open" class="start muted" role="status">
      {{ w.loading }}
    </p>
    <div v-else class="panes">
      <main>
        <h1 class="sr">{{ form.title || w.newForm }}</h1>
        <div v-if="problem" class="note wrong" role="alert">
          <p>{{ problem }}</p>
          <office-button v-if="dirty && !isNew" @click="discard">{{
            w.last
          }}</office-button>
        </div>
        <div class="note">
          <template v-if="open.address">
            <label for="address">{{ w.address }}</label>
            <div class="row">
              <input
                id="address"
                ref="address"
                readonly
                :value="open.address"
              />
              <office-button @click="copy">{{ w.copy }}</office-button>
              <office-button
                look="quiet"
                @click="app.openLink(open.address).catch(() => {})"
                >{{ w.open }}</office-button
              >
            </div>
            <p v-if="dirty" class="muted">{{ w.addressOld }}</p>
          </template>
          <p v-else>{{ w.addressLater }}</p>
        </div>
        <p v-if="open.counts.waiting" class="note">
          {{ w.waiting(open.counts.waiting) }}
        </p>
        <div v-if="refused" class="note">
          <p>{{ w.refusedTitle(refused) }}</p>
          <ul>
            <li v-for="why in reasons" :key="why">{{ why }}</li>
          </ul>
        </div>

        <office-field
          ref="title"
          :label="w.title"
          :max="open.limits.title"
          :hint="`${count(form.title)} / ${open.limits.title}`"
          required
          :value="form.title"
          :error="untitled ? w.titleMissing : ''"
          @input="
            form.title = $event.target.value;
            untitled = false;
          "
        />
        <office-field
          :label="w.intro"
          multiline
          :max="open.limits.intro"
          :hint="`${w.introHint} ${count(form.intro)} / ${open.limits.intro}`"
          :value="form.intro"
          @input="form.intro = $event.target.value"
        />

        <section aria-labelledby="questions">
          <h2 id="questions">
            {{ w.questions }}
            <span class="muted count"
              >{{ form.questions.length }} / {{ open.limits.questions }}</span
            >
          </h2>
          <p class="muted">{{ w.questionsHint }}</p>
          <ol class="questions">
            <li v-for="(q, i) in form.questions" :key="q.key">
              <template v-if="fieldOf(q.key)">
                <span class="grow">
                  {{ fieldOf(q.key)!.label }}
                  <span class="muted">{{ w.kinds[fieldOf(q.key)!.kind] }}</span>
                </span>
                <label class="tick"
                  ><input v-model="q.required" type="checkbox" />{{
                    w.required
                  }}<span class="sr">: {{ fieldOf(q.key)!.label }}</span></label
                >
              </template>
              <span v-else class="grow gone">{{ w.gone(q.label) }}</span>
              <span class="row">
                <office-button
                  look="quiet"
                  :label="w.up(q.label)"
                  :disabled="i === 0"
                  @click="move(i, -1)"
                  >↑</office-button
                >
                <office-button
                  look="quiet"
                  :label="w.down(q.label)"
                  :disabled="i === form.questions.length - 1"
                  @click="move(i, 1)"
                  >↓</office-button
                >
                <office-button
                  look="quiet"
                  :label="w.remove(q.label)"
                  @click="form.questions.splice(i, 1)"
                  >✕</office-button
                >
              </span>
            </li>
            <li>
              <span class="grow"
                >{{ w.email }} <span class="muted">{{ w.emailHint }}</span></span
              >
            </li>
          </ol>
          <template v-if="free.length">
            <h3>{{ w.add }}</h3>
            <p v-if="full" class="muted">{{ w.full(open.limits.questions) }}</p>
            <div v-else class="row wrap">
              <button
                v-for="f in free"
                :key="f.key"
                type="button"
                class="chip"
                :aria-label="w.addNamed(f.label)"
                @click="add(f)"
              >
                + {{ f.label }}
              </button>
            </div>
          </template>
        </section>

        <office-field
          :label="w.thanks"
          multiline
          :max="open.limits.thanks"
          :hint="`${w.thanksHint} ${count(form.thanks)} / ${open.limits.thanks}`"
          :value="form.thanks"
          @input="form.thanks = $event.target.value"
        />
      </main>

      <aside :aria-label="w.preview">
        <header class="bar">
          <h2 class="grow">{{ w.preview }}</h2>
          <office-button :disabled="!!busy" @click="tryIt">{{
            tried ? w.tryAgain : w.try
          }}</office-button>
        </header>
        <p class="muted" role="status">
          {{ busy === "try" ? w.sending : tried ? "" : w.tryHint }}
        </p>
        <section v-if="card" class="card" aria-labelledby="card">
          <h3 id="card" ref="result" tabindex="-1">{{ w.testCard }}</h3>
          <p>
            <span class="tag">{{ card.tag }}</span> <b>{{ card.title }}</b>
          </p>
          <dl>
            <template v-for="v in card.values" :key="v.label">
              <dt>{{ v.label }}</dt>
              <dd>{{ v.text }}</dd>
            </template>
          </dl>
          <div class="row">
            <office-button @click="app.openLink(card.url).catch(() => {})">{{
              w.openCard
            }}</office-button>
            <office-button look="delete" @click="deleteCard">{{
              w.deleteCard
            }}</office-button>
          </div>
        </section>
        <Preview
          ref="preview"
          :page
          :css="open.css"
          :form
          :fields="open.fields"
          :placeholder="w.yourTitle"
          @send="send"
        />
      </aside>
    </div>
  </div>
</template>
