import type { BookContext, BookDraft } from "./bookDraft.ts";
import type { Reach } from "./clientNews.ts";
import { canChooseMail, isAhead, reachOf } from "./clientNews.ts";
import { startOf } from "./sessionTime.ts";

/** Whoever has no email here may still be a client the studio has one of: only the API can tell. */
function reachWho({ client, email, isNewContact }: BookDraft, lead: BookContext["lead"]): Reach | undefined {
  if (lead !== undefined || isNewContact) {
    const typed = lead === undefined ? email.trim() : (lead.email ?? "");
    return typed === "" ? "unknown" : "mail";
  }
  return client === undefined ? undefined : reachOf({ contactByHand: !client.hasEmail });
}

/** How the client would hear of the session; undefined until it is known who that is, and for one in the past. */
function bookingReach(draft: BookDraft, { lead, timeZone }: Pick<BookContext, "lead" | "timeZone">): Reach | undefined {
  const startsAt = startOf(draft, timeZone);
  return startsAt === undefined || isAhead(startsAt) ? reachWho(draft, lead) : undefined;
}

/** Whether staff choose if the client is told: not when that is up to them afterwards, or there is nothing to tell. */
function canChooseTold(draft: BookDraft, context: Pick<BookContext, "lead" | "timeZone">): boolean {
  return canChooseMail(bookingReach(draft, context));
}

export { bookingReach, canChooseTold, reachWho };
