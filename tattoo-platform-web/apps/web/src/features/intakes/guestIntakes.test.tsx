import { cleanup, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { json, stubApi } from "@/testing/stubApi.ts";

import { CLIENT_ID, lead, LEAD_ID, page, summary } from "./intakesFixtures.ts";
import { openIntakes } from "./intakesHarness.ts";

// The requests of a guest artist, who has only those sent to them, and what staff see of whose they are.

const LIST = "GET /intakes";
const READ = `GET /intakes/${LEAD_ID}`;
const PATH = `/app/intakes/${LEAD_ID}`;
const FOR_RITA = { artistId: "40000000-0000-4000-8000-000000000003", artistName: "Rita Ink" };

function buttons(): string[] {
  return screen.getAllByRole("button").map(({ textContent }) => textContent);
}

describe("requests for a guest artist", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("are listed to staff with whose they are, and to the guest without", async () => {
    expect.assertions(2);

    const nova = summary("Rita Nova", FOR_RITA);
    stubApi({ [LIST]: json(200, page([nova], { new: 1 })) });
    openIntakes("/app/intakes");
    const row = await screen.findByRole("link", { name: /Rita Nova/u });

    expect(row.textContent).toContain("Rita Ink");

    cleanup();
    openIntakes("/app/intakes", "guest");
    const own = await screen.findByRole("link", { name: /Rita Nova/u });

    expect(own.textContent).not.toContain("Rita Ink");
  });

  it("say whose they are on the card, and nothing when they are the studio's", async () => {
    expect.assertions(2);

    stubApi({ [READ]: json(200, lead(FOR_RITA)) });
    openIntakes(PATH);

    await expect(screen.findByText("Rita Ink")).resolves.toBeDefined();

    cleanup();
    stubApi({ [READ]: json(200, lead()) });
    openIntakes(PATH);
    await screen.findByText(m.inbox_details_title());

    expect(screen.queryByText(m.inbox_artist())).toBeNull();
  });

  it("let the guest answer and file one, and leave its session, client and erasing to the staff", async () => {
    expect.assertions(2);

    stubApi({ [READ]: json(200, lead(FOR_RITA)) });
    openIntakes(PATH, "guest");
    await screen.findByText(m.inbox_details_title());

    expect(buttons().slice(-3)).toStrictEqual([m.inbox_mark_replied(), m.inbox_mark_booked(), m.inbox_archive()]);
    expect(screen.queryByRole("link", { name: m.session_book() })).toBeNull();
  });

  it("open the client of one when the guest may see them", async () => {
    expect.assertions(1);

    stubApi({ [READ]: json(200, lead({ ...FOR_RITA, client: { id: CLIENT_ID, name: "Rita Visitante" } })) });
    openIntakes(PATH, "guest");
    const link = await screen.findByRole("link", { name: m.inbox_view_client() });

    expect(link.getAttribute("href")).toBe(`/app/clients/${CLIENT_ID}`);
  });

  it("say that none came yet, without the form, which brings them to the studio", async () => {
    expect.assertions(2);

    stubApi({ [LIST]: json(200, page([])) });
    openIntakes("/app/intakes", "guest");

    await expect(screen.findByText(m.inbox_empty())).resolves.toBeDefined();
    expect(screen.queryByRole("link", { name: m.inbox_form_link() })).toBeNull();
  });
});
