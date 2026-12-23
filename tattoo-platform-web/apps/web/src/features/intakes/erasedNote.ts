/**
 * That a request was just erased, so the inbox that takes the card's place says it once. Kept in memory, not in the
 * address, so a reload says nothing.
 */
const note = { isDue: false };

function rememberErased(): void {
  note.isDue = true;
}

function isErasedNoteDue(): boolean {
  return note.isDue;
}

function forgetErased(): void {
  note.isDue = false;
}

export { forgetErased, isErasedNoteDue, rememberErased };
