import { computed, effectScope, reactive, ref, watch } from "vue";
import { apply, diff } from "./change";
import {
  question,
  type Form,
  type Office,
  type OpenForm,
  type SavedForm,
} from "./service";

// Office lets a person make 300 changes an hour. The first ones are saved a
// moment after they stop typing; past BRISK in the hour, one every SLOW, so
// that a long evening of work and a few tries stay under it.
const PAUSE = 1_500;
const LONGEST = 10_000;
const QUICK = 5_000;
const SLOW = 40_000;
const BRISK = 200;
const HOUR = 3_600_000;
const AGAIN = 60_000;

/** When this person changed something, over all forms of the page. */
let changes: number[] = [];
export function counted() {
  const now = Date.now();
  changes = [...changes.filter((at) => now - at < HOUR), now];
}

/** For the tests, which share a page. */
export const forgetChanges = () => (changes = []);

let made = 0;

const complete = (f: Form): Form => ({
  ...f,
  questions: f.questions.map(question),
});

export type Draft = ReturnType<typeof draftOf>;

/**
 * A form somebody changes, saved as they type. mine is on the screen and base
 * is the service's: what differs is what to save, and what others change is
 * brought into both.
 */
export function draftOf(app: Office, o: OpenForm, start?: Form) {
  const { form: _, ...rest } = o;
  const about = reactive<Omit<OpenForm, "form">>(rest);
  const base = ref(complete(o.form));
  const mine = ref(start ?? complete(o.form));
  const saving = ref(false);
  /** What the service said against it, until something changes. */
  const refused = ref("");
  const stopped = ref(false);
  /** When it is saved by itself, if that is far. */
  const later = ref(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let since = 0;
  let missed = false;
  let current: Promise<boolean> | undefined;

  const left = computed(() => diff(base.value, mine.value));
  // A form that says nothing yet is not one more in the list.
  const dirty = computed(
    () =>
      !!left.value &&
      (!!mine.value.id ||
        !!mine.value.title.trim() ||
        mine.value.questions.some((q) => q.label.trim() || q.field))
  );

  function plan(wait?: number) {
    clearTimeout(timer);
    if (!dirty.value) return void (later.value = false);
    const now = Date.now();
    since ||= now;
    if (wait === undefined) {
      const recent = changes.filter((at) => now - at < HOUR);
      const gap = recent.length < BRISK ? QUICK : SLOW;
      const soon = Math.min(now + PAUSE, since + LONGEST);
      wait = Math.max(soon, (recent.at(-1) ?? 0) + gap) - now;
    }
    later.value = wait > LONGEST;
    timer = setTimeout(save, Math.max(0, wait));
  }

  /** Puts what the service has under what is typed since from. */
  function take(theirs: Form, from: Form) {
    if (theirs.version < base.value.version) return;
    const typed = diff(from, mine.value);
    base.value = complete(theirs);
    mine.value = apply(base.value, typed);
  }

  async function send(): Promise<boolean> {
    const sent: Form = JSON.parse(JSON.stringify(mine.value));
    const change = { ...left.value, id: sent.id || undefined };
    clearTimeout(timer);
    saving.value = true;
    refused.value = "";
    counted();
    try {
      const saved = await app.run<SavedForm>("ctoup_forms_save", {
        change: JSON.stringify(change),
      });
      about.address = saved.address;
      stopped.value = false;
      since = 0;
      take(saved.form, sent);
      return true;
    } catch (e) {
      const { code, message } = e as { code?: string; message?: string };
      // The service answered: trying again says the same.
      if (code === "command_failed") refused.value = message ?? "";
      else stopped.value = true;
      return false;
    } finally {
      saving.value = false;
      current = undefined;
      if (missed) void refresh();
      if (!refused.value) plan(stopped.value ? AGAIN : undefined);
    }
  }

  /** Saves now, and says whether the service has the form as it was. */
  async function save(): Promise<boolean> {
    while (current) await current;
    return dirty.value ? (current = send()) : !!mine.value.id;
  }

  /** What others changed, under what is typed here. */
  async function refresh() {
    if (!mine.value.id) return;
    missed = saving.value;
    if (missed) return;
    const o = await app
      .run<OpenForm>("ctoup_forms_open", { id: mine.value.id })
      .catch(() => undefined);
    if (!o) return;
    const { form, ...rest } = o;
    Object.assign(about, rest);
    if (saving.value) missed = true;
    else take(form, base.value);
  }

  const scope = effectScope(true);
  scope.run(() =>
    watch(
      left,
      (now, was) => {
        if (JSON.stringify(now) === JSON.stringify(was)) return;
        refused.value = "";
        if (!saving.value && !stopped.value) plan();
      }
    )
  );
  if (start) plan();

  return reactive({
    key: ++made,
    about,
    mine,
    base,
    dirty,
    saving,
    refused,
    stopped,
    later,
    save,
    refresh,
    end() {
      clearTimeout(timer);
      scope.stop();
    },
  });
}
