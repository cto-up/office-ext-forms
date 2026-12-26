<script setup lang="ts">
import { computed, ref } from "vue";
import Website from "./Website.vue";
import type { Draft } from "./draft";
import { isClosed, type Keep } from "./service";
import type { en } from "./words";

/** Where the answers go, when the form closes, and how long answers are kept. */
const { draft, w } = defineProps<{ draft: Draft; w: typeof en }>();

const { about } = draft;
const { limits, words: page } = about;
const STATES = ["received", "handled", "done"] as const;
const form = computed(() => draft.mine);
const shut = computed(() => isClosed(form.value, about.counts));
const files = computed(() => form.value.questions.some((q) => q.kind === "file"));

const AUDIENCES = ["public", "members", "teams"] as const;
/** Those that may answer: a team that this person does not see is there without its name. */
const others = computed(() => [
  ...about.teams.filter((t) => t.id !== about.team),
  ...form.value.teams
    .filter((id) => !about.teams.some((t) => t.id === id))
    .map((id) => ({ id, name: w.otherTeam })),
]);

function anonymous(e: Event) {
  const { checked } = e.target as HTMLInputElement;
  form.value.anonymous = checked;
  if (checked) form.value.destination = "answers";
}

const KEEPS: Keep[] = ["30_days", "1_year", "until_erased"];
/** A shorter time erases answers: it is asked first. */
const shorter = ref<Keep>();

function keep(e: Event) {
  const select = e.target as HTMLSelectElement;
  const to = select.value as Keep;
  shorter.value = undefined;
  if (!about.counts.kept || KEEPS.indexOf(to) > KEEPS.indexOf(form.value.keepFor))
    return void (form.value.keepFor = to);
  select.value = form.value.keepFor;
  if (to !== form.value.keepFor) shorter.value = to;
}

function yes() {
  form.value.keepFor = shorter.value!;
  shorter.value = undefined;
}

/** What a field for a day and a time takes, where this person is. */
const local = computed(() => {
  if (!form.value.closesAt) return "";
  const at = new Date(form.value.closesAt);
  return new Date(at.getTime() - at.getTimezoneOffset() * 60_000)
    .toISOString()
    .slice(0, 16);
});

function closesAt(e: Event) {
  const { value } = e.target as HTMLInputElement;
  // While a year is typed, it is 0002, then 0020.
  if (value && Number(value.slice(0, 4)) < 2000) return;
  form.value.closesAt = value ? new Date(value).toISOString() : null;
}

function most(e: Event) {
  form.value.maxAnswers = Math.trunc(
    Number((e.target as HTMLInputElement).value) || 0
  );
}

function openAgain() {
  form.value.closesAt = null;
  if (isClosed(form.value, about.counts)) form.value.maxAnswers = 0;
}
</script>

<template>
  <main class="settings">
    <fieldset>
      <legend>{{ w.audience }}</legend>
      <label v-for="a in AUDIENCES" :key="a" class="pick">
        <input v-model="form.audience" type="radio" name="audience" :value="a" />
        <span>{{ w.audiences[a] }}<small>{{ w.audiencesMore[a] }}</small></span>
      </label>
      <div v-if="form.audience === 'teams'" class="teams" role="group" :aria-label="w.whichTeams">
        <label v-for="t in others" :key="t.id" class="pick">
          <input v-model="form.teams" type="checkbox" :value="t.id" />
          <span>{{ t.name }}</span>
        </label>
        <p v-if="!others.length" class="muted">{{ w.noTeams }}</p>
      </div>
      <label class="pick apart">
        <input type="checkbox" :checked="form.anonymous" :disabled="files && !form.anonymous" @change="anonymous" />
        <span
          >{{ w.anonymous
          }}<small>{{ files ? w.filesNotAnonymous : w.anonymousHint(limits.group) }}</small></span
        >
      </label>
    </fieldset>

    <fieldset>
      <legend>{{ w.destination }}</legend>
      <label class="pick">
        <input
          v-model="form.destination"
          type="radio"
          value="cards"
          :disabled="form.anonymous && form.destination === 'answers'"
        />
        <span
          >{{ w.toCards
          }}<small>{{ form.anonymous ? w.anonymousNoCards : w.toCardsMore }}</small></span
        >
      </label>
      <label class="pick">
        <input
          v-model="form.destination"
          type="radio"
          value="answers"
          :disabled="files && form.destination === 'cards'"
        />
        <span
          >{{ w.toAnswers
          }}<small>{{ files ? w.filesNeedCards : w.toAnswersMore }}</small></span
        >
      </label>
    </fieldset>

    <section v-if="form.destination === 'cards' && form.audience === 'public'" aria-labelledby="following">
      <h2 id="following">{{ w.following }}</h2>
      <label class="pick">
        <input v-model="form.follow" type="checkbox" />
        <span>{{ w.follow }}<small>{{ w.followMore }}</small></span>
      </label>
      <template v-if="form.follow">
        <p class="muted">{{ w.statesMore }}</p>
        <office-field
          v-for="s in STATES"
          :key="s"
          v-model="form[s]"
          :label="w.states[s]"
          :hint="w.usually(page[s])"
          :max="limits.state"
        />
      </template>
    </section>

    <Website v-if="form.audience === 'public'" :draft :w />

    <section aria-labelledby="closing">
      <h2 id="closing">{{ w.closing }}</h2>
      <p class="muted">{{ w.closingMore }}</p>
      <div class="pair">
        <div>
          <label for="closes-at">{{ w.closesAt }}</label>
          <input
            id="closes-at"
            type="datetime-local"
            :value="local"
            @change="closesAt"
          />
        </div>
        <div>
          <label for="max-answers">{{ w.maxAnswers }}</label>
          <input
            id="max-answers"
            type="number"
            inputmode="numeric"
            min="1"
            step="1"
            :max="limits.maxAnswers"
            :placeholder="w.noLimit"
            :value="form.maxAnswers || ''"
            @change="most"
          />
        </div>
      </div>
      <div class="row wrap">
        <office-button v-if="shut" @click="openAgain">{{
          w.openAgain
        }}</office-button>
        <office-button
          v-else
          @click="form.closesAt = new Date().toISOString()"
          >{{ w.closeNow }}</office-button
        >
      </div>
      <office-field
        v-model="form.closing"
        multiline
        :label="w.closingWords"
        :hint="w.closingWordsMore"
        :max="limits.closing"
      />
      <office-field
        v-model="form.contact"
        :label="w.contact"
        :hint="w.contactMore"
        :max="limits.contact"
      />
    </section>

    <section aria-labelledby="keeping">
      <h2 id="keeping">{{ w.keeping }}</h2>
      <label for="keep-for">{{ w.keepFor }}</label>
      <select
        id="keep-for"
        aria-describedby="keep-more"
        :value="form.keepFor"
        @change="keep"
      >
        <option v-for="k in KEEPS" :key="k" :value="k">{{ w.keeps[k] }}</option>
      </select>
      <div v-if="shorter" class="note wrong" role="alert">
        <p>{{ w.keepShorter(w.keeps[shorter], about.counts.kept) }}</p>
        <div class="row wrap">
          <office-button look="delete" @click="yes">{{ w.change }}</office-button>
          <office-button @click="shorter = undefined">{{ w.cancel }}</office-button>
        </div>
      </div>
      <p id="keep-more" class="muted">{{ w.keepMore }}</p>
    </section>
  </main>
</template>
