import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { json, onceThen, stubApi } from "@/testing/stubApi.ts";

import type { Intake } from "./intakeQueries.ts";
import { image, INSTAGRAM_URL, lead, LEAD_ID, QUOTE, WHATSAPP_URL } from "./intakesFixtures.ts";
import { openIntakes } from "./intakesHarness.ts";

const READ = `GET /intakes/${LEAD_ID}`;
const CONVERT = `POST /intakes/${LEAD_ID}/client`;
const PATH = `/app/intakes/${LEAD_ID}`;

async function openCard(patch: Partial<Intake> = {}): Promise<void> {
  stubApi({ [READ]: json(200, lead(patch)) });
  openIntakes(PATH);
  await screen.findByRole("heading", { level: 1, name: "Rita Visitante" });
}

function button(name: string): HTMLElement {
  return screen.getByRole("button", { name });
}

function press(name: string): void {
  fireEvent.click(button(name));
}

/** Every fact on the card: what its label says, and the value beside it. */
function facts(): Record<string, string | null | undefined> {
  const labels = [...document.querySelectorAll("dt")];
  return Object.fromEntries(labels.map((label) => [label.textContent, label.nextElementSibling?.textContent]));
}

function stubClipboard(writeText: (text: string) => Promise<void>): void {
  Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
}

function clean(): void {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
}

describe("the reply", () => {
  afterEach(clean);

  it("is WhatsApp in a new tab when there is a phone", async () => {
    expect.assertions(4);

    await openCard();
    const link = screen.getByRole("link", { name: m.inbox_reply_whatsapp() });

    expect(link.getAttribute("href")).toBe(WHATSAPP_URL);
    expect(link.getAttribute("target")).toBe("_blank");
    expect(screen.queryByRole("link", { name: m.inbox_open_instagram() })).toBeNull();
    expect(screen.queryByRole("button", { name: m.inbox_copy() })).toBeNull();
  });

  it("is Instagram and a text to copy for a lead with only a handle", async () => {
    expect.assertions(3);

    await openCard({ instagram: "rita.tinta", quote: { text: QUOTE, instagramUrl: INSTAGRAM_URL } });

    expect(screen.getByRole("link", { name: m.inbox_open_instagram() }).getAttribute("href")).toBe(INSTAGRAM_URL);
    expect(button(m.inbox_copy())).toBeDefined();
    expect(screen.queryByRole("link", { name: m.inbox_reply_whatsapp() })).toBeNull();
  });

  it("is the text alone when there is neither, and says it was copied", async () => {
    expect.assertions(3);

    const writeText = vi.fn<(text: string) => Promise<void>>(() => Promise.resolve());
    await openCard({ quote: { text: QUOTE } });
    stubClipboard(writeText);
    press(m.inbox_copy());
    const said = await screen.findByText(m.inbox_copied());

    expect(said.closest("output")).not.toBeNull();
    expect(writeText).toHaveBeenCalledExactlyOnceWith(QUOTE);
    expect(screen.queryByText(QUOTE)).toBeNull();
  });

  it("shows the text to copy by hand when the clipboard is refused", async () => {
    expect.assertions(1);

    await openCard({ quote: { text: QUOTE } });
    stubClipboard(() => Promise.reject(new DOMException("denied", "NotAllowedError")));
    press(m.inbox_copy());
    await screen.findByText(m.inbox_copy_manual());

    expect(screen.getByText(QUOTE)).toBeDefined();
  });
});

describe("what the visitor gave", () => {
  afterEach(clean);

  it("leaves out what they did not", async () => {
    expect.assertions(1);

    await openCard();
    const labels = Object.keys(facts());

    expect(labels).toStrictEqual([
      m.client_phone_label(),
      m.inbox_zone(),
      m.inbox_size(),
      m.inbox_cover(),
      m.inbox_budget(),
    ]);
  });

  it("shows everything they did", async () => {
    expect.assertions(1);

    await openCard({
      instagram: "rita.tinta",
      email: "rita@example.test",
      styleName: "Fineline",
      heightCm: 8.5,
      firstTattoo: false,
      coverUp: true,
      source: "referral",
      referrerName: "Ana Silva",
      budgetMaxCents: 15_050,
      budgetAcknowledged: true,
      preferredDays: ["mon", "sat"],
      availabilityNote: "depois das 18h",
    });

    expect(facts()).toStrictEqual({
      [m.client_phone_label()]: "+351912345678",
      [m.client_instagram_label()]: "@rita.tinta",
      [m.client_email_label()]: "rita@example.test",
      [m.inbox_zone()]: [m.intake_zone_forearm(), m.intake_view_front(), m.intake_side_left()].join(" · "),
      [m.inbox_size()]: "~14 × 8,5\u00A0cm",
      [m.inbox_style()]: "Fineline",
      [m.inbox_first()]: m.inbox_first_no(),
      [m.inbox_cover()]: m.inbox_yes(),
      [m.inbox_budget()]: `${m.inbox_budget_up_to({ amount: "150,50\u00A0€" })}${m.inbox_budget_seen()}`,
      [m.inbox_days()]: "segunda-feira, sábado",
      [m.inbox_availability()]: "depois das 18h",
      [m.client_source_label()]: m.client_source_referral(),
      [m.inbox_referrer()]: "Ana Silva",
    });
  });

  it("says that the budget is open, and keeps the idea's line breaks", async () => {
    expect.assertions(2);

    await openCard();

    expect(facts()[m.inbox_budget()]).toBe(m.inbox_budget_unsure());
    expect(screen.getByText(/Uma andorinha/u).className).toContain("whitespace-pre-line");
  });

  it("opens each reference in its largest size, and says how the others are", async () => {
    expect.assertions(4);

    await openCard({ references: [image("one"), image("two")], referencesProcessing: 1, referencesFailed: 1 });
    const link = screen.getByRole("link", { name: m.inbox_ref_name({ number: "1" }) });

    expect(link.getAttribute("href")).toBe("/api/media/one/1600.jpg");
    expect(link.querySelector("img")?.getAttribute("srcset")).toBe(
      "/api/media/one/400.jpg 400w, /api/media/one/1600.jpg 1600w",
    );
    expect(screen.getAllByText(m.inbox_ref_processing())).toHaveLength(1);
    expect(screen.getAllByText(m.inbox_ref_failed())).toHaveLength(1);
  });

  it("has no images section when none were sent", async () => {
    expect.assertions(1);

    await openCard();

    expect(screen.queryByRole("heading", { name: m.inbox_refs_title() })).toBeNull();
  });
});

describe("a card there is nothing to show on", () => {
  afterEach(clean);

  it.each([
    [404, "intake_not_found"],
    [400, "invalid_request"],
  ])("says that the request does not exist after a %i %s", async (status, code) => {
    expect.assertions(2);

    stubApi({ [READ]: json(status, { code, message: "" }) });
    openIntakes(PATH);

    await expect(screen.findByRole("alert")).resolves.toHaveProperty("textContent", m.inbox_not_found());

    expect(screen.queryByRole("button", { name: m.common_retry() })).toBeNull();
  });

  it("says the same when the request goes while it is open", async () => {
    expect.assertions(1);

    const gone = json(404, { code: "intake_not_found", message: "" });
    const before = json(200, lead());
    stubApi({ [READ]: onceThen(before, gone), [CONVERT]: gone });
    openIntakes(PATH);
    fireEvent.click(await screen.findByRole("button", { name: m.client_create() }));
    await screen.findByText(m.inbox_not_found());

    expect(screen.queryByRole("button", { name: m.client_create() })).toBeNull();
  });

  it("asks nothing for a guest, and says the area is not theirs", async () => {
    expect.assertions(2);

    const seen = stubApi({});
    openIntakes(PATH, "guest");

    await expect(screen.findByText(m.forbidden_for_guest())).resolves.toBeDefined();

    expect(seen).toStrictEqual([]);
  });

  it("goes back to the filter it was opened from", async () => {
    expect.assertions(1);

    stubApi({ [READ]: json(200, lead()) });
    openIntakes(`${PATH}?status=booked`);
    const back = await screen.findByRole("link", { name: m.inbox_back() });

    expect(back.getAttribute("href")).toBe("/app/intakes?status=booked");
  });
});
