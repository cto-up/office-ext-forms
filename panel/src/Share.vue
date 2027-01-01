<script setup lang="ts">
import { encode } from "uqr";
import { computed, nextTick, ref, useTemplateRef } from "vue";
import type { Office, Recipient, Settings } from "./service";
import type { en } from "./words";

/** The link of the form, copied, and its QR code. */
const { app, id, chat, address, audience, sites, w } = defineProps<{
  app: Office;
  id: string;
  /** With whom the conversation is that Forms was opened from. */
  chat?: Recipient;
  address: string;
  audience: Settings["audience"];
  /** How many websites show the form. */
  sites: number;
  w: typeof en;
}>();
const emit = defineEmits<{ open: []; try: []; website: [] }>();

const dialog = useTemplateRef<HTMLDialogElement>("dialog");
const box = useTemplateRef<HTMLInputElement>("box");
const said = ref("");

const qr = computed(() => {
  const { data, size } = encode(address, { ecc: "M", border: 4 });
  const path = data
    .flatMap((row, y) => row.map((on, x) => (on ? `M${x} ${y}h1v1h-1z` : "")))
    .join("");
  return { size, path };
});

function copy() {
  box.value?.focus();
  box.value?.select();
  said.value = document.execCommand("copy") ? w.copied : w.copyByHand;
}

/** Office asks before it writes to them. What they may open stays as it is. */
async function send(known?: Recipient) {
  said.value = "";
  try {
    const to = known ? [known] : await app.pickPeople({ max: 10 });
    await app.send({ to, path: `answer/${id}/sent` });
    said.value = w.sentIt;
  } catch (e) {
    const { code, message } = e as { code?: string; message?: string };
    if (code !== "cancelled") said.value = message || w.sendFailed;
  }
}

async function show() {
  said.value = "";
  dialog.value!.showModal();
  await nextTick();
  if (address) copy();
}

function website() {
  dialog.value!.close();
  emit("website");
}

function tryIt() {
  dialog.value!.close();
  emit("try");
}
defineExpose({ show });
</script>

<template>
  <dialog
    ref="dialog"
    aria-labelledby="share"
    @click.self="dialog!.close()"
  >
    <div class="share">
      <h2 id="share">{{ w.shareTitle }}</h2>
      <p v-if="!address" role="alert">{{ w.noAddress }}</p>
      <template v-else>
        <div class="link">
          <label for="address">{{ w.link }}</label>
          <div class="row">
            <input id="address" ref="box" readonly :value="address" />
            <office-button look="primary" @click="copy">{{ w.copy }}</office-button>
          </div>
          <div class="row wrap send">
            <office-button v-if="chat" @click="send(chat)">{{
              w.sendTo(chat.name)
            }}</office-button>
            <office-button @click="send()">{{ w.sendIt }}</office-button>
          </div>
          <p class="said" role="status">{{ said }}</p>
          <p class="muted">{{ w.shareHints[audience] }} {{ w.shareLive }}</p>
          <p v-if="audience === 'public'" class="website">
            <office-button look="quiet" @click="website">{{
              sites ? w.websiteCode : w.website
            }}</office-button>
          </p>
        </div>
        <figure>
          <svg
            role="img"
            :aria-label="w.qr"
            :viewBox="`0 0 ${qr.size} ${qr.size}`"
            shape-rendering="crispEdges"
          >
            <rect width="100%" height="100%" fill="#fff" />
            <path :d="qr.path" fill="#000" />
          </svg>
          <figcaption class="muted">{{ w.qrHint }}</figcaption>
        </figure>
      </template>
      <div class="row wrap actions">
        <office-button @click="tryIt">{{ w.try }}</office-button>
        <office-button v-if="address" look="quiet" @click="emit('open')">{{
          w.open
        }}</office-button>
        <span class="grow"></span>
        <office-button look="quiet" @click="dialog!.close()">{{
          w.close
        }}</office-button>
      </div>
    </div>
  </dialog>
</template>
