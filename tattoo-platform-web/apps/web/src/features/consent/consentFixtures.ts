import type { ClientConsents, ConsentRecord } from "./consentQueries.ts";

/** A client with no consent recorded on any channel. */
const NO_CONSENTS: ClientConsents = { current: {}, history: { items: [], total: 0 } };

/** Email consent given on paper. */
const GRANTED: ConsentRecord = {
  id: "60000000-0000-4000-8000-000000000001",
  channel: "email",
  status: "granted",
  proof: "Formulário em papel, 10/12",
  wordingVersion: "consent-v1",
  recordedBy: "10000000-0000-4000-8000-000000000001",
  createdAt: "2026-12-10T10:00:00Z",
};

/** The same client leaving later through a campaign email's unsubscribe link. */
const LEFT: ConsentRecord = {
  id: "60000000-0000-4000-8000-000000000002",
  channel: "email",
  status: "withdrawn",
  proof: "unsubscribe_link",
  wordingVersion: "consent-v1",
  createdAt: "2026-12-12T10:00:00Z",
};

export { GRANTED, LEFT, NO_CONSENTS };
