import { inject, provide, type InjectionKey } from "vue";
import type { Field, Limit, PageWord, Question } from "./service";
import type { en } from "./words";

/** What each part of the form's editor reads. */
export interface Editing {
  w: typeof en;
  /** The words the public page adds. */
  page: Record<PageWord, string>;
  limits: Record<Limit, number>;
  fields: Field[];
  /** The fields that a question asks already. */
  asked: Set<string>;
  answers: number;
  questions: Question[];
  /** The kinds of files, by their key. */
  fileKinds: Record<string, string>;
}

const key: InjectionKey<Editing> = Symbol("editing");
export const provideEditing = (e: Editing) => provide(key, e);
export const useEditing = () => inject(key)!;
