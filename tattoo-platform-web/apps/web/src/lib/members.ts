import type { components } from "@tp/api-client";

import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

type MemberRole = components["schemas"]["Membership"]["role"];
type SpotDates = components["schemas"]["SpotDates"];

const ROLE_LABELS: Readonly<Record<MemberRole, () => string>> = {
  owner: () => m.member_role_owner(),
  artist: () => m.member_role_artist(),
  assistant: () => m.member_role_assistant(),
  guest: () => m.member_role_guest(),
};

/** A member's role, in the active locale. */
function roleLabel(role: MemberRole): string {
  return ROLE_LABELS[role]();
}

/** A guest spot's days, such as "12–20 de janeiro". They are calendar days, so they are read and shown in UTC. */
function formatSpotDates(spot: SpotDates): string {
  const format = new Intl.DateTimeFormat(getLocale(), { day: "numeric", month: "long", timeZone: "UTC" });
  return format.formatRange(new Date(`${spot.startsOn}T00:00:00Z`), new Date(`${spot.endsOn}T00:00:00Z`));
}

export type { MemberRole, SpotDates };
export { formatSpotDates, roleLabel };
