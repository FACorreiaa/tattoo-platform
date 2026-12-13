import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { clientsKey, failureMessage } from "@/features/clients/clientQueries.ts";
import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, codeOf, retryOnlyFailures } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

type ClientConsents = components["schemas"]["ClientConsents"];
type ConsentChannel = components["schemas"]["ConsentChannel"];
type ConsentInput = components["schemas"]["ConsentInput"];
type ConsentRecord = components["schemas"]["ConsentRecord"];
type ConsentStatus = components["schemas"]["ConsentStatus"];

/** The wording version the server stores with every record (`consent.WordingVersion`). */
const CONSENT_WORDING_VERSION = "consent-v1";
/** The proof the server writes for a withdrawal made through an unsubscribe link. */
const UNSUBSCRIBE_LINK_PROOF = "unsubscribe_link";

const CONSENT_CHANNELS: readonly ConsentChannel[] = ["email", "whatsapp"];
const CONSENT_STATUSES: readonly ConsentStatus[] = ["granted", "withdrawn"];

const CHANNEL_LABELS: Readonly<Record<ConsentChannel, () => string>> = {
  email: () => m.consent_channel_email(),
  whatsapp: () => m.consent_channel_whatsapp(),
};

const STATUS_LABELS: Readonly<Record<ConsentStatus, () => string>> = {
  granted: () => m.consent_status_granted(),
  withdrawn: () => m.consent_status_withdrawn(),
};

/** The exact text the client agrees to, per channel, as version `consent-v1`. */
const WORDING: Readonly<Record<ConsentChannel, () => string>> = {
  email: () => m.consent_wording_email(),
  whatsapp: () => m.consent_wording_whatsapp(),
};

/** How a record was given, in words: the unsubscribe link's machine value is never shown as it is. */
function proofText(proof: string): string {
  return proof === UNSUBSCRIBE_LINK_PROOF ? m.consent_proof_unsubscribe_link() : proof;
}

const CONSENT_REFUSALS: Readonly<Record<string, () => string>> = {
  invalid_consent_channel: () => m.consent_invalid_channel(),
  invalid_consent_status: () => m.consent_invalid_status(),
};

/** What to say for a refusal of a consent operation; `fallback` for the rest. */
function consentFailureMessage(error: unknown, fallback: () => string): string {
  const code = codeOf(error);
  const say = code === undefined ? undefined : CONSENT_REFUSALS[code];
  return say === undefined ? failureMessage(error, fallback) : say();
}

async function fetchConsents(clientId: string): Promise<ClientConsents> {
  const { data, error, response } = await apiClient.GET("/clients/{clientId}/consents", {
    params: { path: { clientId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("GET /clients/{clientId}/consents", response, error);
  }
  return data;
}

/** Under the client keys, so a write to the client refreshes them with the rest. Any member may read. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function consentsQuery(studioSlug: string, clientId: string) {
  return queryOptions({
    queryKey: [...clientsKey(studioSlug), "consents", clientId],
    queryFn: () => fetchConsents(clientId),
    retry: retryOnlyFailures,
  });
}

async function recordConsent(clientId: string, body: ConsentInput): Promise<ConsentRecord> {
  const { data, error, response } = await apiClient.POST("/clients/{clientId}/consents", {
    params: { path: { clientId } },
    body,
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /clients/{clientId}/consents", response, error);
  }
  return data;
}

export type { ClientConsents, ConsentChannel, ConsentInput, ConsentRecord, ConsentStatus };
export {
  CHANNEL_LABELS,
  CONSENT_CHANNELS,
  CONSENT_STATUSES,
  CONSENT_WORDING_VERSION,
  consentFailureMessage,
  consentsQuery,
  proofText,
  recordConsent,
  STATUS_LABELS,
  WORDING,
};
