import type { PostNote } from "./postForm.ts";

/**
 * What the new-post page did just before moving to the post's own address, so the editor there says it
 * once. Kept in memory, not in the address, so a reload says nothing.
 */
const created: { postId?: string; note?: PostNote } = {};

function rememberCreated(postId: string, note: PostNote): void {
  created.postId = postId;
  created.note = note;
}

/** The note left for `postId`, if the page before was the one that created it. */
function createdNoteFor(postId: string): PostNote | undefined {
  return created.postId === postId ? created.note : undefined;
}

function forgetCreated(): void {
  delete created.postId;
  delete created.note;
}

export { createdNoteFor, forgetCreated, rememberCreated };
