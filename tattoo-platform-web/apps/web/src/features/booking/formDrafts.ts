import type { FormAnswers } from "./formAnswers.ts";

/**
 * What was typed in each form that is open, by its page's entry in the browser's history, so that a change of language,
 * which remounts the page, keeps it. Only in memory: a reload forgets it, and no answer reaches the browser's storage.
 */
const drafts = new Map<string, FormAnswers>();

function draftOf(entry: string): FormAnswers | undefined {
  return drafts.get(entry);
}

function keepDraft(entry: string, answers: FormAnswers): void {
  drafts.set(entry, answers);
}

function dropDraft(entry: string): void {
  drafts.delete(entry);
}

export { draftOf, dropDraft, keepDraft };
