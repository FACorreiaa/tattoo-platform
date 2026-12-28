import type { components } from "@tp/api-client";

type PublicAppointment = components["schemas"]["PublicAppointment"];
type PublicBooking = components["schemas"]["PublicBooking"];
type PublicService = components["schemas"]["PublicService"];

const LISBON = "Europe/Lisbon";
const STUDIO_NAME = "Estúdio Tinta Demo";
/** A Monday, ten in the morning in Lisbon. */
const NOW = new Date("2027-01-04T10:00:00Z");

const ONLINE: PublicService = {
  id: "5a1f3a52-6d5e-4a80-9d0f-0d1f7a2f0001",
  name: "Fine line",
  description: "Traço fino, com desenho próprio.",
  priceCents: 15_000,
  priceFrom: true,
  durationMinutes: 120,
  depositCents: 5000,
  bookableOnline: true,
};
const BY_QUOTE: PublicService = {
  ...ONLINE,
  id: "5a1f3a52-6d5e-4a80-9d0f-0d1f7a2f0002",
  name: "Sessão longa",
  description: "",
  priceFrom: false,
  depositCents: 0,
  bookableOnline: false,
};
const LEONOR = { id: "7b2f3a52-6d5e-4a80-9d0f-0d1f7a2f0001", displayName: "Leonor Vaz" };
const RUI = { id: "7b2f3a52-6d5e-4a80-9d0f-0d1f7a2f0002", displayName: "Rui Pena" };

const POLICIES = {
  version: 1,
  deposit: "O sinal guarda a hora.",
  cancellation: "Avisa com 48 horas.",
  minAge: 18,
  preCare: "Come antes de vir.",
  aftercare: "Lava com água morna.",
};

const OFFER: PublicBooking = {
  open: true,
  timeZone: LISBON,
  services: [ONLINE, BY_QUOTE],
  artists: [LEONOR],
  policies: POLICIES,
};

/** Tuesday at ten and at eleven, and Wednesday at ten, in Lisbon. */
const TUESDAY_TEN = "2027-01-05T10:00:00Z";
const TUESDAY_ELEVEN = "2027-01-05T11:00:00Z";
const WEDNESDAY_TEN = "2027-01-06T10:00:00Z";
const SLOTS = [TUESDAY_TEN, TUESDAY_ELEVEN, WEDNESDAY_TEN];

const TOKEN = "Zm9vYmFyYmF6cXV4Zm9vYmFyYmF6cXV4Zm9vYmFyYmF";

const APPOINTMENT: PublicAppointment = {
  status: "requested",
  serviceName: "Fine line",
  artistName: "Leonor Vaz",
  startsAt: TUESDAY_TEN,
  endsAt: "2027-01-05T12:00:00Z",
  timeZone: LISBON,
  depositCents: 5000,
  depositPaid: false,
  policies: POLICIES,
  canCancel: true,
  form: "closed",
};

export {
  APPOINTMENT,
  BY_QUOTE,
  LEONOR,
  NOW,
  OFFER,
  ONLINE,
  POLICIES,
  RUI,
  SLOTS,
  STUDIO_NAME,
  TOKEN,
  TUESDAY_ELEVEN,
  TUESDAY_TEN,
  WEDNESDAY_TEN,
};
