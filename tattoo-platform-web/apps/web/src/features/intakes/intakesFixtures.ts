import type { Intake, IntakeCounts, IntakeList, IntakeSummary } from "./intakeQueries.ts";

const LEAD_ID = "80000000-0000-4000-8000-000000000001";
const CLIENT_ID = "00000000-0000-4000-8000-000000000009";
const WHATSAPP_URL = "https://wa.me/351912345678?text=Ola";
const INSTAGRAM_URL = "https://www.instagram.com/rita.tinta/";
const QUOTE = "Olá Rita, obrigado pelo teu pedido.";
const NO_COUNTS: IntakeCounts = { new: 0, replied: 0, booked: 0, archived: 0 };

/** A lead with a phone, as the API answers it; `patch` changes what a test is about. */
function lead(patch: Partial<Intake> = {}): Intake {
  return {
    id: LEAD_ID,
    status: "new",
    name: "Rita Visitante",
    phone: "+351912345678",
    locale: "pt-PT",
    coverUp: false,
    idea: "Uma andorinha\nem voo.",
    placement: { view: "front", zone: "forearm", side: "left" },
    widthCm: 14,
    budgetAcknowledged: false,
    preferredDays: [],
    mode: "form",
    createdAt: "2026-12-19T14:05:00Z",
    statusChangedAt: "2026-12-19T14:05:00Z",
    references: [],
    referencesProcessing: 0,
    referencesFailed: 0,
    quote: { text: QUOTE, whatsappUrl: WHATSAPP_URL },
    ...patch,
  };
}

function summary(name: string, patch: Partial<IntakeSummary> = {}): IntakeSummary {
  return {
    id: `id-${name.replaceAll(" ", "-")}`,
    status: "new",
    name,
    zone: "ribs",
    widthCm: 12.5,
    createdAt: new Date().toISOString(),
    ...patch,
  };
}

function page(items: IntakeSummary[], counts: Partial<IntakeCounts> = {}, nextCursor?: string): IntakeList {
  return { items, counts: { ...NO_COUNTS, ...counts }, ...(nextCursor === undefined ? {} : { nextCursor }) };
}

function image(id: string): Intake["references"][number] {
  return {
    mediaId: id,
    width: 1600,
    height: 1200,
    sources: [
      { box: 400, width: 400, height: 300, url: `/api/media/${id}/400.jpg` },
      { box: 1600, width: 1600, height: 1200, url: `/api/media/${id}/1600.jpg` },
    ],
  };
}

export { CLIENT_ID, image, INSTAGRAM_URL, lead, LEAD_ID, page, QUOTE, summary, WHATSAPP_URL };
