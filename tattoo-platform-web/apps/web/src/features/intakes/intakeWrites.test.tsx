import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { forgetMatched, matchedNoteFor } from "@/features/clients/matchedNote.ts";
import { m } from "@/paraglide/messages.js";
import { empty, held, json, onceThen, stubApi } from "@/testing/stubApi.ts";

import type { Intake } from "./intakeQueries.ts";
import { CLIENT_ID, lead, LEAD_ID } from "./intakesFixtures.ts";
import { CLIENT_PAGE, openIntakes } from "./intakesHarness.ts";

const READ = `GET /intakes/${LEAD_ID}`;
const STATUS = `POST /intakes/${LEAD_ID}/status`;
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

function buttons(): (string | null)[] {
  return screen.getAllByRole("button").map((element) => element.textContent);
}

function clean(): void {
  cleanup();
  vi.unstubAllGlobals();
}

describe("the lead's status", () => {
  afterEach(clean);

  it.each<[Intake["status"], () => string[]]>([
    ["new", () => [m.inbox_mark_replied(), m.inbox_mark_booked(), m.inbox_archive(), m.client_create()]],
    ["replied", () => [m.inbox_mark_booked(), m.inbox_archive(), m.client_create()]],
    ["booked", () => [m.inbox_archive(), m.client_create()]],
    ["archived", () => [m.inbox_restore(), m.client_create()]],
  ])("offers only the moves a %s lead has", async (status, expected) => {
    expect.assertions(1);

    await openCard({ status });

    expect(buttons()).toStrictEqual(expected());
  });

  it("is sent once for a double tap, and focus goes to what is said about it", async () => {
    expect.assertions(3);

    const replied = lead({ status: "replied" });
    const seen = stubApi({ [READ]: json(200, lead()), [STATUS]: json(200, replied) });
    openIntakes(PATH);
    const mark = await screen.findByRole("button", { name: m.inbox_mark_replied() });
    fireEvent.click(mark);
    fireEvent.click(mark);
    const words = m.inbox_moved({ status: m.inbox_filter_replied() });
    const said = await screen.findByText(words);

    expect(seen.filter(({ key }) => key === STATUS).map(({ body }) => body)).toStrictEqual([{ status: "replied" }]);
    expect(document.activeElement).toBe(said);
    expect(screen.queryByRole("button", { name: m.inbox_mark_replied() })).toBeNull();
  });

  it("is shown as it is now when someone else changed it first", async () => {
    expect.assertions(2);

    const before = json(200, lead());
    const after = json(200, lead({ status: "archived" }));
    stubApi({
      [READ]: onceThen(before, after),
      [STATUS]: json(409, { code: "invalid_transition", message: "" }),
    });
    openIntakes(PATH);
    fireEvent.click(await screen.findByRole("button", { name: m.inbox_mark_replied() }));

    await expect(screen.findByRole("button", { name: m.inbox_restore() })).resolves.toBeDefined();

    expect(screen.getByRole("alert").textContent).toBe(m.inbox_changed_elsewhere());
  });

  it("stays when the change fails, and says so", async () => {
    expect.assertions(2);

    stubApi({ [READ]: json(200, lead()), [STATUS]: empty(500) });
    openIntakes(PATH);
    fireEvent.click(await screen.findByRole("button", { name: m.inbox_archive() }));

    await expect(screen.findByRole("alert")).resolves.toHaveProperty("textContent", m.inbox_change_failed());

    expect(button(m.inbox_archive())).toBeDefined();
  });
});

describe("the lead's client", () => {
  afterEach(clean);

  it("is a link once there is one, and not something to create", async () => {
    expect.assertions(2);

    await openCard({ client: { id: CLIENT_ID, name: "Rita Visitante" } });

    expect(screen.getByRole("link", { name: m.inbox_view_client() }).getAttribute("href")).toBe(
      `/app/clients/${CLIENT_ID}`,
    );
    expect(screen.queryByRole("button", { name: m.client_create() })).toBeNull();
  });

  it("is created once for a double tap, and opens", async () => {
    expect.assertions(2);

    const answer = held();
    const seen = stubApi({ [READ]: json(200, lead()), [CONVERT]: answer.handler });
    const { pathname } = openIntakes(PATH);
    const create = await screen.findByRole("button", { name: m.client_create() });
    fireEvent.click(create);
    fireEvent.click(create);
    answer.release(Response.json({ clientId: CLIENT_ID, created: true }));

    await screen.findByText(CLIENT_PAGE);

    expect(pathname()).toBe(`/app/clients/${CLIENT_ID}`);
    expect(seen.filter(({ key }) => key === CONVERT)).toHaveLength(1);
  });

  it.each([true, false])(
    "leaves a note for the client's page only when there was one already (created: %s)",
    async (created) => {
      expect.assertions(1);

      forgetMatched();
      stubApi({ [READ]: json(200, lead()), [CONVERT]: json(200, { clientId: CLIENT_ID, created }) });
      openIntakes(PATH);
      fireEvent.click(await screen.findByRole("button", { name: m.client_create() }));
      await screen.findByText(CLIENT_PAGE);

      expect(matchedNoteFor(CLIENT_ID)).toBe(!created);
    },
  );

  it("can be asked for again when it could not be created", async () => {
    expect.assertions(2);

    stubApi({ [READ]: json(200, lead()), [CONVERT]: empty(500) });
    openIntakes(PATH);
    fireEvent.click(await screen.findByRole("button", { name: m.client_create() }));

    await expect(screen.findByRole("alert")).resolves.toHaveProperty("textContent", m.inbox_convert_failed());

    expect(button(m.client_create()).getAttribute("aria-disabled")).toBeNull();
  });
});
