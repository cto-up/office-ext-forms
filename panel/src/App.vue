<script setup lang="ts">
import type { OfficeToast } from "office-app-sdk/parts";
import { onUnmounted, provide, reactive, ref, useTemplateRef, watch } from "vue";
import FormList from "./FormList.vue";
import FormPage from "./FormPage.vue";
import type { Form, Office } from "./service";
import { wordsIn } from "./words";

const { app } = defineProps<{ app: Office }>();
const w = wordsIn(app.context.locale);
const NEW = "new";

const at = ref(app.context.page?.path ?? "");
/** What was typed and not saved, by form: it is there when they come back. */
const drafts = reactive(new Map<string, Form>());
const toast = useTemplateRef<OfficeToast>("toast");

function go(path: string) {
  at.value = path;
  app.navigate(path);
}

watch(
  () => drafts.size > 0,
  (some) => app.setUnsaved(some)
);
onUnmounted(app.onNavigate((path) => (at.value = path)));
provide("say", (sentence: string) => toast.value?.show(sentence));
</script>

<template>
  <FormList v-if="!at" :app :w :drafts @open="go" @make="go(NEW)" />
  <FormPage
    v-else
    :key="at"
    :id="at === NEW ? '' : at"
    :app
    :w
    :drafts
    @back="go('')"
  />
  <office-toast ref="toast" />
</template>
