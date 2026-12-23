/**
 * The client a request was just linked to because the studio had them already, so their page says it once.
 * Kept in memory, not in the address, so a reload says nothing.
 */
const matched: { clientId?: string } = {};

function rememberMatched(clientId: string): void {
  matched.clientId = clientId;
}

/** Whether the page before linked a request to `clientId`. */
function matchedNoteFor(clientId: string): boolean {
  return matched.clientId === clientId;
}

function forgetMatched(): void {
  delete matched.clientId;
}

export { forgetMatched, matchedNoteFor, rememberMatched };
