import type { Campaign, CampaignMessage, CampaignPreview } from "./campaignQueries.ts";

const CAMPAIGN_ID = "30000000-0000-4000-8000-000000000001";
const BRONZE_ID = "40000000-0000-4000-8000-000000000001";

const DRAFT: Campaign = {
  id: CAMPAIGN_ID,
  kind: "promo",
  channel: "whatsapp",
  name: "Promoção de inverno",
  audience: { tierIds: [BRONZE_ID], includeUntiered: false },
  body: "Olá {name}, tens {discount} de desconto.",
  status: "draft",
  createdAt: "2026-12-10T10:00:00Z",
  counts: { queued: 0, sent: 0, skipped: 0, failed: 0 },
};

const SENT: Campaign = {
  ...DRAFT,
  status: "sent",
  sentAt: "2026-12-11T10:00:00Z",
  counts: { queued: 2, sent: 5, skipped: 1, failed: 0 },
};

const PREVIEW: CampaignPreview = {
  eligible: 12,
  excluded: { noConsent: 3, noContact: 1 },
  sample: {
    clientId: "00000000-0000-4000-8000-000000000001",
    clientName: "Ana Sousa",
    body: "Olá Ana, tens 5% de desconto.",
    waLink: "https://wa.me/351912345678?text=Ol%C3%A1",
  },
  missingTierIds: [],
};

const TIERS = {
  items: [{ id: BRONZE_ID, rank: 1, name: "Bronze", minScore: 50, discountPct: 5, perks: "" }],
  total: 1,
};

const ANA_MESSAGE: CampaignMessage = {
  id: "50000000-0000-4000-8000-000000000001",
  clientId: "00000000-0000-4000-8000-000000000001",
  clientName: "Ana Sousa",
  status: "queued",
  body: "Olá Ana, tens 5% de desconto.",
  waLink: "https://wa.me/351912345678?text=Ol%C3%A1%20Ana",
  phone: "+351912345678",
};

const BEA_MESSAGE: CampaignMessage = {
  id: "50000000-0000-4000-8000-000000000002",
  clientId: "00000000-0000-4000-8000-000000000002",
  clientName: "Beatriz Lima",
  status: "queued",
  body: "Olá Beatriz, tens 5% de desconto.",
  waLink: "https://wa.me/351923456789?text=Ol%C3%A1%20Beatriz",
  phone: "+351923456789",
};

export { ANA_MESSAGE, BEA_MESSAGE, BRONZE_ID, CAMPAIGN_ID, DRAFT, PREVIEW, SENT, TIERS };
