import type { components } from "@tp/api-client";

type Summary = components["schemas"]["GuestSpotSummary"];

const TENANT_ID = "7e6a09bb-d4bd-4bf7-8d18-075bc5e5c6fa";
const SPOT_ID = "20000000-0000-4000-8000-000000000001";
const DEMO = { slug: "demo", name: "Estúdio Tinta Demo", defaultLocale: "pt-PT" };
// Midday UTC: the same calendar day in every time zone the test machine may run in.
const OPENS_AT = "2027-01-05T12:00:00Z";
const INVITED: Summary = {
  id: SPOT_ID,
  startsOn: "2027-01-19",
  endsOn: "2027-01-26",
  status: "invited",
  access: "upcoming",
  accessOpensAt: OPENS_AT,
  accessClosesAt: "2027-02-03T00:00:00Z",
  timeZone: "Europe/Lisbon",
};
const UPCOMING: Summary = { ...INVITED, status: "confirmed" };
const ENDED: Summary = { ...INVITED, status: "confirmed", access: "ended" };
const CANCELLED: Summary = { ...INVITED, status: "cancelled", access: "cancelled" };
const ACTIVE: Summary = { ...INVITED, status: "confirmed", access: "active" };

/** `GET /me` for the demo guest at the demo studio, with `spot` (or none). */
function guestMe(spot: Summary | undefined): unknown {
  return {
    email: "guest@estudio.test",
    // oxlint-disable-next-line unicorn/no-null -- the API's own answer for an unset locale
    locale: null,
    activeTenant: DEMO,
    activeTenantId: TENANT_ID,
    memberships: [{ tenant: DEMO, role: "guest", ...(spot === undefined ? {} : { guestSpot: spot }) }],
    uploadsAvailable: true,
  };
}

export type { Summary };
export { ACTIVE, CANCELLED, DEMO, ENDED, guestMe, INVITED, OPENS_AT, SPOT_ID, TENANT_ID, UPCOMING };
