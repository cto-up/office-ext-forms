<script setup lang="ts">
import { computed, inject, nextTick, onMounted, onUnmounted, ref, useTemplateRef } from "vue";
import type { Draft } from "./draft";
import Editor from "./Editor.vue";
import { refusedIn, type Office, type Reason } from "./service";
import Share from "./Share.vue";
import TryIt from "./TryIt.vue";
import type { en } from "./words";

const { draft, app, w, fresh } = defineProps<{
  draft: Draft;
  app: Office;
  w: typeof en;
  /** It was just begun: the next thing to type is its title. */
  fresh: boolean;
}>();
const emit = defineEmits<{ back: []; deleted: []; last: [] }>();
const say = inject<(sentence: string) => void>("say")!;

const trying = ref(false);
const untitled = ref(false);
const problem = ref("");
const editor = useTemplateRef<InstanceType<typeof Editor>>("editor");
const share = useTemplateRef<InstanceType<typeof Share>>("share");

const { about } = draft;
const refused = computed(() => refusedIn(about.counts));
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

async function titled(): Promise<boolean> {
  untitled.value = !draft.mine.title.trim();
  if (!untitled.value) return true;
  trying.value = false;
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

async function deleteForm() {
  problem.value = "";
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
        @pick="deleteForm"
      />
      <office-button @click="tryIt">{{ trying ? w.edit : w.try }}</office-button>
      <office-button look="primary" @click="shareIt">{{ w.share }}</office-button>
    </header>
    <h1 class="sr">{{ draft.mine.title || w.newForm }}</h1>
    <div class="notes">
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
      <template v-if="!trying">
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
        <p v-if="about.counts.answers" class="note">
          {{ w.answered(about.counts.answers) }}
        </p>
      </template>
    </div>
    <TryIt v-if="trying" :id="draft.mine.id" :app :w />
    <main v-show="!trying" class="editor">
      <Editor ref="editor" :draft :w />
    </main>
    <Share
      ref="share"
      :address="about.address ?? ''"
      :w
      @try="trying || tryIt()"
      @open="app.openLink(about.address!).catch(() => {})"
    />
  </div>
</template>
