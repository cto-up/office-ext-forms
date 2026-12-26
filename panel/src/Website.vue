<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from "vue";
import type { Draft } from "./draft";
import type { en } from "./words";

/** The websites that show the form, and the code to paste there. */
const { draft, w } = defineProps<{ draft: Draft; w: typeof en }>();

const { about } = draft;
const form = computed(() => draft.mine);
const typed = ref("");
const wrong = ref("");
const said = ref("");
const box = useTemplateRef<HTMLInputElement>("box");
const code = useTemplateRef<HTMLTextAreaElement>("code");
const full = computed(() => form.value.sites.length >= about.limits.sites);

const tag = computed(() => {
  const all = about.address?.slice(0, -form.value.id.length);
  return all && `<script src="${all}embed" data-form="${form.value.id}" async></` + "script>";
});

/** The start of an address, as the service takes it, or nothing. */
function originOf(address: string) {
  const text = address.trim();
  try {
    const { protocol, origin } = new URL(/^[a-z]+:\/\//i.test(text) ? text : `https://${text}`);
    return protocol === "https:" && text ? origin : "";
  } catch {
    return "";
  }
}

function add() {
  const site = originOf(typed.value);
  said.value = "";
  wrong.value = !site ? w.siteWrong : form.value.sites.includes(site) ? w.siteThere : "";
  if (wrong.value) return box.value?.focus();
  form.value.sites = [...form.value.sites, site];
  typed.value = "";
  said.value = w.siteAdded(site);
}

async function remove(site: string) {
  form.value.sites = form.value.sites.filter((s) => s !== site);
  said.value = w.siteRemoved(site);
  await nextTick();
  box.value?.focus();
}

function copy() {
  code.value?.focus();
  code.value?.select();
  said.value = document.execCommand("copy") ? w.codeCopied : w.codeByHand;
}
</script>

<template>
  <section aria-labelledby="website">
    <h2 id="website">{{ w.onWebsite }}</h2>
    <p class="muted">{{ w.onWebsiteMore }} {{ w.siteCookies }}</p>
    <ul v-if="form.sites.length" class="sites">
      <li v-for="s in form.sites" :key="s" class="row">
        <span class="grow">{{ s }}</span>
        <office-button look="quiet" :label="w.removeSite(s)" @click="remove(s)">×</office-button>
      </li>
    </ul>
    <p v-if="full" class="muted">{{ w.sitesFull(about.limits.sites) }}</p>
    <div v-else class="site">
      <label for="site">{{ w.site }}</label>
      <div class="row">
        <input
          id="site"
          ref="box"
          v-model="typed"
          inputmode="url"
          autocapitalize="off"
          spellcheck="false"
          :aria-invalid="!!wrong || undefined"
          aria-describedby="site-hint site-wrong"
          @keydown.enter.prevent="add"
        />
        <office-button @click="add">{{ w.addSite }}</office-button>
      </div>
      <p id="site-hint" class="muted">{{ w.siteHint }}</p>
      <p id="site-wrong" class="wrong-text" role="alert">{{ wrong }}</p>
    </div>
    <template v-if="form.sites.length && tag">
      <label for="site-code">{{ w.siteCode }}</label>
      <textarea id="site-code" ref="code" class="code" readonly rows="5" :value="tag"></textarea>
      <div class="row wrap">
        <office-button @click="copy">{{ w.copyCode }}</office-button>
      </div>
    </template>
    <p class="said" role="status">{{ said }}</p>
  </section>
</template>
