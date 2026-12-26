<script setup lang="ts">
import Bars from "./Bars.vue";
import type { Block } from "./service";
import type { en } from "./words";

/** The answers to each question, added up. */
const { locale, w } = defineProps<{ questions: Block[]; summed: number; locale: string; w: typeof en }>();

const number = new Intl.NumberFormat(locale, {
  maximumFractionDigits: 2,
});
const spread = (b: Block) =>
  w.average(
    number.format(b.average!),
    number.format(b.lowest!),
    number.format(b.highest!)
  );
</script>

<template>
  <section
    v-for="(b, i) in questions"
    :key="i"
    class="block"
    :aria-labelledby="`block-${i}`"
  >
    <h3 :id="`block-${i}`">{{ b.label || w.question }}</h3>
    <p class="muted">
      {{ b.gone ? `${w.goneQuestion} · ` : "" }}{{ w.answers(b.answered) }}
      <template v-if="b.average !== undefined"> · {{ spread(b) }}</template>
    </p>
    <template v-if="b.answered">
      <Bars
        v-if="b.as === 'tick'"
        :counts="[
          {
            label: w.tickedBy,
            n: b.answered,
            share: Math.round((100 * b.answered) / summed),
          },
        ]"
      />
      <ol v-else-if="b.as === 'ranking'" class="ranking">
        <li v-for="(c, j) in b.counts" :key="j">
          {{ c.label }}
          <span class="muted">{{
            c.place ? w.place(number.format(c.place)) : w.neverPicked
          }}</span>
        </li>
      </ol>
      <Bars v-else-if="b.counts" :counts="b.counts" />
      <div
        v-else-if="b.lines"
        class="wide"
        tabindex="0"
        role="group"
        :aria-labelledby="`block-${i}`"
      >
        <table>
          <thead>
            <tr>
              <td></td>
              <th v-for="(c, j) in b.lines[0]?.counts" :key="j" scope="col">
                {{ c.label }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(l, j) in b.lines" :key="j">
              <th scope="row">{{ l.label }}</th>
              <td v-for="(c, k) in l.counts" :key="k">
                {{ c.n }} · {{ c.share }}&nbsp;%
                <span class="bar-of" aria-hidden="true"
                  ><span :style="{ width: `${c.share}%` }"></span
                ></span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <template v-else-if="b.quoted">
        <ul class="texts">
          <li v-for="(t, j) in b.quoted.texts" :key="j">{{ t }}</li>
        </ul>
        <p v-if="b.answered > b.quoted.texts.length" class="muted">
          {{ w.latest(b.quoted.texts.length) }}
        </p>
      </template>
    </template>
  </section>
</template>
