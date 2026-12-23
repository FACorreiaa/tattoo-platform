import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { forgetMatched, matchedNoteFor } from "@/features/clients/matchedNote.ts";
import { m } from "@/paraglide/messages.js";
import { empty, held, json, onceThen, stubApi } from "@/testing/stubApi.ts";

import type { Intake } from "./intakeQueries.ts";
import { CLIENT_ID, lead, LEAD_ID, page } from "./intakesFixtures.ts";
import { CLIENT_PAGE, openIntakes } from "./intakesHarness.ts";

const READ = `GET /intakes/${LEAD_ID}`;
const STATUS = `POST /intakes/${LEAD_ID}/status`;
const CONVERT = `POST /intakes/${LEAD_ID}/client`;
const ERASE = `DELETE /intakes/${LEAD_ID}`;
const LISTS = "GET /intakes";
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

/** Opens the dialog and presses its "Eliminar". */
async function confirmErase(): Promise<void> {
  fireEvent.click(await screen.findByRole("button", { name: m.inbox_delete() }));
  await screen.findByRole("dialog", { name: m.inbox_delete_title() });
  fireEvent.click(button(m.inbox_delete_confirm()));
}

function clean(): void {
  cleanup();
  vi.unstubAllGlobals();
}

describe("the lead's status", () => {
  afterEach(clean);

  it.each<[Intake["status"], () => string[]]>([
    [
      "new",
      () => [m.inbox_mark_replied(), m.inbox_mark_booked(), m.inbox_archive(), m.client_create(), m.inbox_delete()],
    ],
    ["replied", () => [m.inbox_mark_booked(), m.inbox_archive(), m.client_create(), m.inbox_delete()]],
    ["booked", () => [m.inbox_archive(), m.client_create(), m.inbox_delete()]],
    ["archived", () => [m.inbox_restore(), m.client_create(), m.inbox_delete()]],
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

describe("erasing the lead", () => {
  afterEach(clean);

  it("asks first, and sends nothing when it is called off", async () => {
    expect.assertions(3);

    const seen = stubApi({ [READ]: json(200, lead()) });
    openIntakes(PATH);
    fireEvent.click(await screen.findByRole("button", { name: m.inbox_delete() }));
    const dialog = await screen.findByRole("dialog", { name: m.inbox_delete_title() });

    expect(dialog.textContent).toContain(m.inbox_delete_body({ name: "Rita Visitante" }));

    fireEvent.click(button(m.common_cancel()));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    expect(seen.filter(({ key }) => key === ERASE)).toStrictEqual([]);
  });

  it.each([
    ["erased now", empty()],
    ["gone already", json(404, { code: "intake_not_found", message: "" })],
  ])("goes back to the inbox it was opened from, without asking for it again (%s)", async (_what, answer) => {
    expect.assertions(5);

    const seen = stubApi({
      [READ]: json(200, lead({ status: "replied" })),
      [ERASE]: answer,
      [LISTS]: json(200, page([], { new: 1 })),
    });
    const { pathname } = openIntakes(`${PATH}?status=replied`);
    await confirmErase();

    await expect(screen.findByText(m.inbox_empty_filter())).resolves.toBeDefined();

    expect(pathname()).toBe("/app/intakes");
    expect(document.activeElement?.textContent).toBe(m.inbox_deleted());
    expect(seen.filter(({ key }) => key === ERASE)).toHaveLength(1);
    expect(seen.filter(({ key }) => key === READ)).toHaveLength(1);
  });

  it("shows that the request is gone on a card drawn again before the answer", async () => {
    expect.assertions(2);

    const answer = held();
    const gone = json(404, { code: "intake_not_found", message: "" });
    const read = { answer: json(200, lead()) };
    stubApi({
      [READ]: (request) => read.answer(request),
      [ERASE]: answer.handler,
      [LISTS]: json(200, page([], { new: 1 })),
    });
    const { history } = openIntakes(PATH);
    await confirmErase();
    history.push("/app/intakes");
    await screen.findByText(m.inbox_empty_filter());
    history.push(PATH);
    await screen.findByRole("heading", { level: 1, name: "Rita Visitante" });
    read.answer = gone;
    answer.release(new Response(undefined, { status: 204 }));

    await expect(screen.findByText(m.inbox_not_found())).resolves.toBeDefined();

    expect(screen.queryByRole("heading", { level: 1, name: "Rita Visitante" })).toBeNull();
  });

  it("cannot be asked for while another change is on its way", async () => {
    expect.assertions(1);

    stubApi({ [READ]: json(200, lead()), [STATUS]: held().handler });
    openIntakes(PATH);
    fireEvent.click(await screen.findByRole("button", { name: m.inbox_archive() }));

    await screen.findByRole("button", { name: m.inbox_archive(), busy: true });

    expect(button(m.inbox_delete())).toHaveProperty("disabled", true);
  });

  it("is not offered once the lead has a client, and says so when it got one meanwhile", async () => {
    expect.assertions(2);

    const client = { id: CLIENT_ID, name: "Rita Visitante" };
    const before = json(200, lead());
    const after = json(200, lead({ client }));
    stubApi({
      [READ]: onceThen(before, after),
      [ERASE]: json(409, { code: "intake_has_client", message: "" }),
      [LISTS]: json(200, page([], { new: 1 })),
    });
    openIntakes(PATH);
    await confirmErase();

    await expect(screen.findByText(m.inbox_changed_elsewhere())).resolves.toBeDefined();

    expect(screen.queryByRole("button", { name: m.inbox_delete() })).toBeNull();
  });

  it("stays when it fails, and says so", async () => {
    expect.assertions(2);

    stubApi({ [READ]: json(200, lead()), [ERASE]: empty(500), [LISTS]: json(200, page([])) });
    openIntakes(PATH);
    await confirmErase();

    await expect(screen.findByRole("alert")).resolves.toHaveProperty("textContent", m.inbox_delete_failed());

    expect(screen.getByRole("heading", { level: 1, name: "Rita Visitante" })).toBeDefined();
  });
});
