/**
 * That a client was just deleted, so the list that takes the page's place says it once, with how many of
 * their sessions may still be in an artist's calendar. Kept in memory, not in the address, so a reload
 * says nothing.
 */
const note = { calendarEventsLeft: undefined as number | undefined };

function rememberErasedClient(calendarEventsLeft: number): void {
  note.calendarEventsLeft = calendarEventsLeft;
}

/** Undefined when no client was just deleted. */
function erasedClientNote(): number | undefined {
  return note.calendarEventsLeft;
}

function forgetErasedClient(): void {
  note.calendarEventsLeft = undefined;
}

export { erasedClientNote, forgetErasedClient, rememberErasedClient };
