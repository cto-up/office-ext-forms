<script setup lang="ts">
import { computed, inject, nextTick, onMounted, onUnmounted, ref, useTemplateRef } from "vue";
import Answers from "./Answers.vue";
import type { Draft } from "./draft";
import Editor from "./Editor.vue";
import { isClosed, refusedIn, type Office, type Reason, type Recipient } from "./service";
import Settings from "./Settings.vue";
import Share from "./Share.vue";
import TryIt from "./TryIt.vue";
import type { en } from "./words";

const { draft, app, w, fresh, part, chat } = defineProps<{
  draft: Draft;
  app: Office;
  w: typeof en;
  /** It was just begun: the next thing to type is its title. */
  fresh: boolean;
  /** What of the form is shown: "" for its questions, answers or settings. */
  part: string;
  chat?: Recipient;
}>();
const emit = defineEmits<{ back: []; deleted: []; last: []; part: [part: string] }>();
const say = inject<(sentence: string) => void>("say")!;

const trying = ref(false);
const untitled = ref(false);
/** Said before the form is deleted: how many answers go with it. */
const deleting = ref(false);
const problem = ref("");
const editor = useTemplateRef<InstanceType<typeof Editor>>("editor");
const share = useTemplateRef<InstanceType<typeof Share>>("share");

const { about } = draft;
const refused = computed(() => refusedIn(about.counts));
const parts = computed(() => [
  ["", w.questions],
  ["answers", about.counts.few ? w.answersOf : `${w.answersOf} (${about.counts.answers})`],
  ["settings", w.settings],
]);
const reasons = computed(() =>
  Object.entries(about.counts.refused).map(([why, n]) =>
    w.reasons[why as Reason](n)
  )
);
const waits = computed(
  () => draft.dirty && !draft.saving && (draft.later || draft.stopped)
);
const state = computed(() => {
  if (draft.refused) return w.notSaved;
  if (waits.value) return w.notSavedYet;
  if (draft.dirty || draft.saving) return w.saving;
  return draft.mine.id ? w.saved : "";
});

function show(what: string) {
  trying.value = false;
  if (what !== part) emit("part", what);
}

async function titled(): Promise<boolean> {
  untitled.value = !draft.mine.title.trim();
  if (!untitled.value) return true;
  show("");
  await nextTick();
  editor.value?.focusTitle();
  return false;
}

async function shareIt() {
  if (!(await titled())) return;
  // While the click still counts, or the browser does not copy.
  if (about.address) {
    void draft.save();
    return share.value?.show();
  }
  if (await draft.save()) share.value?.show();
}

async function tryIt() {
  if (trying.value) return void (trying.value = false);
  if ((await titled()) && (await draft.save())) trying.value = true;
}

async function askDelete() {
  await draft.refresh();
  if (about.counts.kept || about.counts.few) deleting.value = true;
  else await deleteForm();
}

async function deleteForm() {
  problem.value = "";
  deleting.value = false;
  try {
    await app.run("ctoup_forms_delete", { id: draft.mine.id });
    say(w.deleted);
    emit("deleted");
  } catch (e) {
    const { code, message } = e as { code?: string; message?: string };
    if (code !== "cancelled") problem.value = message || w.failed;
  }
}

onMounted(async () => {
  if (!fresh) return;
  await nextTick();
  editor.value?.focusTitle();
});
onUnmounted(app.onRefresh(() => void draft.refresh()));
</script>

<template>
  <div class="page">
    <header class="bar">
      <office-button look="quiet" :label="w.back" @click="emit('back')"
        >←</office-button
      >
      <p class="grow state">
        <span class="muted" role="status">{{ state }}</span>
        <office-button v-if="waits" look="quiet" @click="draft.save()">{{
          w.saveNow
        }}</office-button>
      </p>
      <office-menu
        v-if="draft.mine.id"
        :label="w.more"
        :items="[{ id: 'delete', label: w.delete, look: 'delete' }]"
        @pick="askDelete"
      />
      <office-button @click="tryIt">{{ trying ? w.edit : w.try }}</office-button>
      <office-button look="primary" @click="shareIt">{{ w.share }}</office-button>
    </header>
    <h1 class="sr">{{ draft.mine.title || w.newForm }}</h1>
    <nav v-if="draft.mine.id" class="parts" :aria-label="w.parts">
      <button
        v-for="[what, label] in parts"
        :key="what"
        type="button"
        :aria-current="!trying && what === part ? 'page' : undefined"
        @click="show(what)"
      >
        {{ label }}
      </button>
    </nav>
    <div class="notes">
      <div v-if="deleting" class="note wrong" role="alert">
        <p>{{ about.counts.few ? w.deleteFew : w.deleteKept(about.counts.kept) }}</p>
        <div class="row wrap">
          <office-button look="delete" @click="deleteForm">{{
            w.delete
          }}</office-button>
          <office-button @click="deleting = false">{{ w.keep }}</office-button>
        </div>
      </div>
      <p v-if="isClosed(draft.mine, about.counts)" class="note">
        {{ w.closedNow }}
        <office-button v-if="part !== 'settings'" look="quiet" @click="show('settings')">{{
          w.settings
        }}</office-button>
      </p>
      <div v-if="draft.refused || problem" class="note wrong" role="alert">
        <p>{{ draft.refused || problem }}</p>
        <office-button
          v-if="draft.refused && draft.mine.id"
          @click="emit('last')"
          >{{ w.last }}</office-button
        >
      </div>
      <p v-else-if="draft.stopped && draft.dirty" class="note wrong" role="alert">
        {{ w.stopped }}
      </p>
      <p v-if="untitled && !draft.mine.title.trim()" class="note wrong" role="alert">
        {{ w.titleMissing }}
      </p>
      <template v-if="!trying && part !== 'settings'">
        <p v-if="about.counts.waiting" class="note">
          {{ w.waiting(about.counts.waiting) }}
        </p>
        <p v-if="about.counts.files" class="note">
          {{ w.filesWaiting(about.counts.files) }}
        </p>
        <div v-if="refused" class="note">
          <p>{{ w.refusedTitle(refused) }}</p>
          <ul>
            <li v-for="why in reasons" :key="why">{{ why }}</li>
          </ul>
        </div>
        <p v-if="about.counts.answers && !part" class="note">
          {{ w.answered(about.counts.answers) }}
        </p>
      </template>
    </div>
    <TryIt
      v-if="trying"
      :id="draft.mine.id"
      :cards="draft.mine.destination === 'cards'"
      :app
      :w
    />
    <Answers v-else-if="part === 'answers'" :id="draft.mine.id" :app :w />
    <Settings v-else-if="part === 'settings'" :draft :w />
    <main v-show="!trying && !part" class="editor">
      <Editor ref="editor" :draft :w />
    </main>
    <Share
      ref="share"
      :id="draft.mine.id"
      :app
      :chat
      :address="about.address ?? ''"
      :audience="draft.mine.audience"
      :sites="draft.mine.sites.length"
      @website="show('settings')"
      :w
      @try="trying || tryIt()"
      @open="app.openLink(about.address!).catch(() => {})"
    />
  </div>
</template>
