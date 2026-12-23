import type { APIRequestContext, APIResponse } from "@playwright/test";

import type { Studio } from "./images.ts";

// A visitor's request, sent through the public API as the form does. The API stores five an hour from one
// address and takes thirty, refused ones included: count what every spec sends (`intake.spec.ts` sends two).

const TOKEN_HEADER = "X-Tp-Intake";
const PUBLIC = "/api/public/studios/demo";
/** Ofcom keeps +44 7700 900000 to 900999 for drama: nobody answers. The specs' fixed numbers are under these. */
const DRAMA_PHONES = Array.from({ length: 500 }, (_unused, index) => `+447700900${500 + index}`);

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

async function json(response: APIResponse, what: string): Promise<Record<string, unknown>> {
  const body: unknown = await response.json().catch(() => undefined);
  if (!response.ok() || !isRecord(body)) {
    throw new Error(`${what} answered ${response.status()}: ${JSON.stringify(body)}`);
  }
  return body;
}

/** A number no client of the studio has: the seed never deletes clients, and earlier runs made some. */
async function unusedPhone({ request }: Studio): Promise<string> {
  for (const phone of DRAMA_PHONES) {
    // oxlint-disable-next-line no-await-in-loop -- the first free one ends the search
    const { items } = await json(await request.get(`/api/clients?q=${encodeURIComponent(phone)}`), "GET /clients");
    if (Array.isArray(items) && items.length === 0) {
      return phone;
    }
  }
  throw new Error("every drama number is some client's: the local database needs a clean-up");
}

interface Lead {
  name: string;
  phone: string;
  idea: string;
  /** Sent as the lead's reference images. */
  references: readonly Buffer[];
}

/** Uploads one reference for the draft `token`: its media id. Its variants are made later, by a job. */
async function uploadReference(visitor: APIRequestContext, token: string, jpeg: Buffer): Promise<string> {
  const headers = { [TOKEN_HEADER]: token };
  const { mediaId, uploadUrl, uploadHeaders } = await json(
    await visitor.post(`${PUBLIC}/intake/uploads`, {
      headers,
      data: { kind: "reference", contentType: "image/jpeg", bytes: jpeg.length },
    }),
    "POST /intake/uploads",
  );
  const put = await visitor.put(String(uploadUrl), {
    headers: Object.fromEntries(Object.entries(uploadHeaders ?? {}).map(([name, value]) => [name, String(value)])),
    data: jpeg,
  });
  if (!put.ok()) {
    throw new Error(`the upload PUT answered ${put.status()}`);
  }
  await json(await visitor.post(`${PUBLIC}/intake/uploads/${String(mediaId)}/complete`, { headers }), "complete");
  return String(mediaId);
}

/** Sends `lead` to the demo studio as `visitor`, a request context without the studio's session. */
async function submitLead(visitor: APIRequestContext, lead: Lead): Promise<void> {
  const { token } = await json(await visitor.post(`${PUBLIC}/intake/sessions`), "POST /intake/sessions");
  const referenceMediaIds = await Promise.all(
    lead.references.map((jpeg) => uploadReference(visitor, String(token), jpeg)),
  );
  const response = await visitor.post(`${PUBLIC}/intakes`, {
    headers: { [TOKEN_HEADER]: String(token) },
    data: {
      source: "instagram",
      firstTattoo: true,
      coverUp: false,
      idea: lead.idea,
      placement: { view: "front", zone: "forearm", side: "left" },
      widthCm: 14,
      referenceMediaIds,
      budgetMaxCents: 15_000,
      budgetAcknowledged: true,
      asKnownClient: false,
      name: lead.name,
      phone: lead.phone,
      preferredDays: ["sat"],
      locale: "pt-PT",
      mode: "form",
    },
  });
  if (!response.ok()) {
    throw new Error(`POST /intakes answered ${response.status()}: ${await response.text()}`);
  }
}

/** How many requests of the signed-in studio are new, from `GET /intakes`. */
async function newLeads({ request }: Studio): Promise<number> {
  const { counts } = await json(await request.get("/api/intakes?status=new"), "GET /intakes");
  return isRecord(counts) ? Number(counts["new"]) : Number.NaN;
}

export type { Lead };
export { newLeads, submitLead, unusedPhone };
