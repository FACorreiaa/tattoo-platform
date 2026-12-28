import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import type { Routes } from "@/testing/stubApi.ts";
import { json } from "@/testing/stubApi.ts";

import { agenda, session } from "./agendaFixtures.ts";
import { bodies, press } from "./agendaHarness.ts";
import { answering, CANCEL, MOVE, openAgenda, READ_FORM, SESSION_PATH } from "./agendaPagesHarness.ts";
import { ASKED, INES, TOMAS } from "./requestsHarness.ts";
import { buttons, changing, OVER } from "./sessionHarness.ts";
import { pinClock } from "./settingsHarness.ts";

// The agenda as a guest artist has it: their own sessions, and when the others are busy.

const BUSY = { artistName: "Leonor Vaz", startsAt: "2027-01-05T10:00:00Z", endsAt: "2027-01-05T12:00:00Z" };
/** A session staff booked for a client the guest cannot open: a name, and nothing to reach them by. */
const BY_NAME = { client: undefined, contact: { name: INES }, contactByHand: true } as const;

const CONFIRM_TOMAS = `POST /agenda/appointments/${TOMAS.id}/confirm`;

function links(): string[] {
  return screen.getAllByRole("link").map((link) => link.getAttribute("href") ?? "");
}

/** Opens their session, once it is there. */
async function openOwn(routes: Routes): Promise<ReturnType<typeof openAgenda>> {
  const page = openAgenda(SESSION_PATH, { role: "guest", routes });
  await screen.findByRole("heading", { level: 1 });
  await screen.findByText(m.session_when());
  return page;
}

function openCancel(): Promise<HTMLElement> {
  press(m.session_cancel());
  return screen.findByRole("dialog");
}

describe("the agenda of a guest", () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("has their week, with the others' sessions as busy times that open nothing", async () => {
    expect.assertions(3);

    openAgenda("/app/agenda", { role: "guest", routes: answering({ appointments: [session()], occupied: [BUSY] }) });
    const busy = await screen.findByText(m.agenda_occupied());
    const row = busy.closest("li");

    expect(row?.textContent).toContain("11:00");
    expect(row?.textContent).toContain("Leonor Vaz");
    expect(links().filter((href) => href.startsWith("/app/agenda/6"))).toStrictEqual([SESSION_PATH]);
  });

  it("offers nothing that is the staff's, and asks the API for none of it", async () => {
    expect.assertions(3);

    const routes = answering({ remindersToSend: 1 });
    const { seen } = openAgenda("/app/agenda?reminders=open", { role: "guest", routes });
    await screen.findByText(m.agenda_week_empty());

    expect(screen.queryByRole("heading", { name: m.reminders_count_one({ count: "1" }) })).toBeNull();
    expect(links().filter((href) => !href.startsWith("/app/agenda?"))).toStrictEqual([]);
    expect([...new Set(seen.map(({ key }) => key))]).toStrictEqual(["GET /agenda"]);
  });

  it("lets them confirm a request, and leaves out a client record they cannot open", async () => {
    expect.assertions(4);

    let requests = [session(TOMAS)];
    const { seen } = openAgenda("/app/agenda", {
      role: "guest",
      routes: {
        "GET /agenda": () => Response.json(agenda({ requests })),
        [CONFIRM_TOMAS]: () => {
          requests = [];
          return Response.json({ appointment: session({ ...TOMAS, status: "confirmed", revision: 2 }) });
        },
      },
    });
    const section = await screen.findByRole("region", { name: m.requests_title() });
    press(m.request_confirm_named({ name: "Tomás Rego" }));
    await screen.findByText(m.session_tell_guest());

    expect(bodies(seen, CONFIRM_TOMAS)).toHaveLength(1);
    expect(section.textContent).toContain("Tomás Rego");
    expect(screen.queryByText(m.request_client_created())).toBeNull();
    expect(screen.queryByRole("button", { name: m.session_message_prepare() })).toBeNull();
  });
});

describe("a guest's session", () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("can be moved or called off, and its terms only read", async () => {
    expect.assertions(3);

    const { seen } = await openOwn(changing({ depositCents: 2000 }, {}, {}));

    expect(buttons()).toStrictEqual([m.session_move(), m.session_cancel()]);
    expect(screen.queryByRole("checkbox")).toBeNull();

    await waitFor(() => {
      expect(bodies(seen, READ_FORM)).toHaveLength(1);
    });
  });

  it("asks how it went once it is over", async () => {
    expect.assertions(1);

    await openOwn(changing(OVER, {}, {}));

    expect(buttons()).toStrictEqual(expect.arrayContaining([m.agenda_status_completed(), m.agenda_status_no_show()]));
  });

  it("says that a client without an email is not told, with no message to prepare", async () => {
    expect.assertions(5);

    const called = { ...BY_NAME, status: "cancelled" } as const;
    const { seen } = await openOwn(changing(BY_NAME, called, { [CANCEL]: session(called) }));

    expect(screen.getByText(m.session_tell_guest())).toBeDefined();

    const dialog = await openCancel();

    expect(within(dialog).getByText(m.session_tell_guest())).toBeDefined();

    fireEvent.click(within(dialog).getByRole("button", { name: m.session_cancel() }));
    await screen.findByText(m.session_cancelled());

    expect(bodies(seen, CANCEL)).toHaveLength(1);
    expect(screen.getByText(m.session_tell_guest())).toBeDefined();
    expect(screen.queryByRole("button", { name: m.session_message_prepare() })).toBeNull();
  });

  it("chooses whether a client with an email hears of the new time", async () => {
    expect.assertions(2);

    const { seen } = await openOwn({
      ...changing(ASKED, {}, {}),
      [MOVE]: json(200, { appointment: session(ASKED), warnings: [] }),
    });
    press(m.session_move());

    await expect(screen.findByRole("checkbox", { name: m.session_tell() })).resolves.toBeDefined();
    expect(bodies(seen, MOVE)).toStrictEqual([]);
  });
});
