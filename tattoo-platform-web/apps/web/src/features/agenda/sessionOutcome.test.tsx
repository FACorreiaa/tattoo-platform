import { act, cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { onceThen } from "@/testing/stubApi.ts";

import { session } from "./agendaFixtures.ts";
import { bodies, errorOf, plain, press } from "./agendaHarness.ts";
import { OUTCOME, READ_SESSION, reading } from "./agendaPagesHarness.ts";
import { buttons, changing, openSession, OVER, refusal, saved, typeField, WHATSAPP } from "./sessionHarness.ts";
import { pinClock } from "./settingsHarness.ts";

const HOUR_AND_A_SECOND = 3_601_000;
const COMPLETED = { ...OVER, status: "completed" } as const;
const MISSED = { ...OVER, status: "no_show" } as const;

describe("how a session went", () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("is asked only once it has started, without a reload", async () => {
    expect.assertions(3);

    vi.useFakeTimers({ shouldAdvanceTime: true, now: new Date("2027-01-04T09:00:00Z") });
    await openSession(reading({ whatsappUrl: WHATSAPP }));

    expect(buttons()).toStrictEqual([m.session_move(), m.session_cancel(), m.session_edit()]);
    expect(screen.getByRole("link", { name: /WhatsApp/u }).getAttribute("href")).toBe(WHATSAPP);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(HOUR_AND_A_SECOND);
    });

    expect(buttons()).toStrictEqual([
      m.agenda_status_completed(),
      m.agenda_status_no_show(),
      m.session_move(),
      m.session_cancel(),
      m.session_edit(),
    ]);
  });

  it("asks what was paid, starting at the price, and says where it went", async () => {
    expect.assertions(4);

    const { seen } = await openSession(changing(OVER, COMPLETED, { [OUTCOME]: session(COMPLETED) }));
    press(m.agenda_status_completed());
    const paid = screen.getByLabelText(m.session_paid_label());

    expect(paid).toHaveProperty("value", "80");

    typeField(m.session_paid_label(), "120");
    press(m.agenda_artist_save());
    const note = await screen.findByText(
      (text) => plain(text) === plain(m.session_completed({ amount: "120\u00A0€" })),
    );

    expect(note.closest("[tabindex]")).toBe(document.activeElement);
    expect(bodies(seen, OUTCOME)).toStrictEqual([{ outcome: "completed", valueCents: 12_000 }]);
    expect(buttons()).toStrictEqual([m.session_fix_no_show(), m.session_edit()]);
  });

  it("takes nothing paid for an answer, but not a blank", async () => {
    expect.hasAssertions();

    const { seen } = await openSession(changing(OVER, COMPLETED, { [OUTCOME]: session(COMPLETED) }));
    press(m.agenda_status_completed());
    typeField(m.session_paid_label(), "");
    press(m.agenda_artist_save());

    const paid = screen.getByLabelText(m.session_paid_label());

    expect(errorOf(paid)).toBe(m.session_error_paid());
    expect(bodies(seen, OUTCOME)).toStrictEqual([]);

    typeField(m.session_paid_label(), "0");
    press(m.agenda_artist_save());
    await waitFor(() => {
      expect(bodies(seen, OUTCOME)).toStrictEqual([{ outcome: "completed", valueCents: 0 }]);
    });
  });

  it("records that nobody came, and asks for no amount", async () => {
    expect.assertions(3);

    const { seen } = await openSession(changing(OVER, MISSED, { [OUTCOME]: session(MISSED) }));
    press(m.agenda_status_no_show());

    await expect(screen.findByText(m.session_missed())).resolves.toBeDefined();
    expect(bodies(seen, OUTCOME)).toStrictEqual([{ outcome: "no_show" }]);
    expect(buttons()).toStrictEqual([m.session_fix_completed(), m.session_edit()]);
  });

  it("can be corrected from done to missed, and says that the amount is gone", async () => {
    expect.assertions(2);

    const { seen } = await openSession(changing(COMPLETED, MISSED, { [OUTCOME]: session(MISSED) }));
    press(m.session_fix_no_show());

    await expect(screen.findByText(m.session_missed_undone())).resolves.toBeDefined();
    expect(bodies(seen, OUTCOME)).toStrictEqual([{ outcome: "no_show" }]);
  });

  it("shows how the session is now when another tab changed it first", async () => {
    expect.assertions(3);

    const now = { ...OVER, status: "cancelled" } as const;
    await openSession({
      [READ_SESSION]: onceThen(saved(OVER), saved(now)),
      [OUTCOME]: refusal("invalid_transition"),
    });
    press(m.agenda_status_completed());
    press(m.agenda_artist_save());

    await expect(screen.findByText(m.session_changed_elsewhere())).resolves.toBeDefined();
    expect(screen.getByText(m.agenda_status_cancelled())).toBeDefined();
    expect(buttons()).toStrictEqual([]);
  });

  it("says when the studio's clock is behind this one", async () => {
    expect.assertions(1);

    await openSession({ ...reading(OVER), [OUTCOME]: refusal("too_early") });
    press(m.agenda_status_no_show());

    await expect(screen.findByText(m.session_too_early())).resolves.toBeDefined();
  });
});
