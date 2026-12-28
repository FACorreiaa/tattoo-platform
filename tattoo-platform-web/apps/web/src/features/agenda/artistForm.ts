import { characterCount } from "@/features/portfolio/portfolioQueries.ts";
import { m } from "@/paraglide/messages.js";

import type { AgendaArtist, AgendaArtistInput } from "./agendaQueries.ts";
import type { Checked } from "./useDraftForm.ts";
import type { WeekDraft } from "./weekForm.ts";
import { checkWeek, weekOf } from "./weekForm.ts";

/** The API's limit (`internal/features/agenda/availability.go`). */
const MAX_NAME = 60;

/** An artist's settings as they are typed. */
interface ArtistDraft {
  displayName: string;
  bookableOnline: boolean;
  week: WeekDraft;
}

interface ArtistErrors {
  displayName?: string;
  /** What is wrong with a range, by its key. */
  ranges?: Readonly<Record<string, string>>;
  /** What the API refused about the week as a whole. */
  week?: string;
}

/**
 * The artist's public name. Until they have one, a guest's is the one in the invitation, and anyone else's their
 * email: only staff see these pages.
 */
function artistLabel({ displayName, guestName, email }: AgendaArtist): string {
  return displayName ?? guestName ?? email;
}

function draftOfArtist({ displayName, guestName, bookableOnline, rules }: AgendaArtist): ArtistDraft {
  return { displayName: displayName ?? guestName ?? "", bookableOnline, week: weekOf(rules) };
}

function checkArtist(draft: ArtistDraft): Checked<ArtistErrors, AgendaArtistInput> {
  const displayName = draft.displayName.trim();
  const { errors: ranges, rules } = checkWeek(draft.week);
  const errors: ArtistErrors = {
    ...(displayName === "" || characterCount(displayName) > MAX_NAME ? { displayName: m.agenda_error_name() } : {}),
    ...(Object.keys(ranges).length > 0 ? { ranges } : {}),
  };
  return Object.keys(errors).length > 0
    ? { errors }
    : { errors, input: { displayName, bookableOnline: draft.bookableOnline, rules } };
}

function artistErrorsOf(code: string | undefined): ArtistErrors | undefined {
  if (code === "invalid_display_name") {
    return { displayName: m.agenda_error_name() };
  }
  return code === "invalid_rules" ? { week: m.agenda_error_week() } : undefined;
}

export type { ArtistDraft, ArtistErrors };
export { artistErrorsOf, artistLabel, checkArtist, draftOfArtist };
