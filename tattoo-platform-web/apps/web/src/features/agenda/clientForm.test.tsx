import { cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import type { Handler } from "@/testing/stubApi.ts";
import { json, offline } from "@/testing/stubApi.ts";

import { press } from "./agendaHarness.ts";
import { READ_FORM, reading } from "./agendaPagesHarness.ts";
import { openSession } from "./sessionHarness.ts";
import { pinClock } from "./settingsHarness.ts";

const OK = 200;
const FORM = {
  details: {
    idea: "Um feto\nno braço",
    budgetCents: 25_050,
    widthCm: 12.5,
    placement: { view: "front", zone: "forearm", side: "left" },
    designNotes: "Traço fino",
  },
  policyVersion: 3,
  submittedAt: "2027-01-03T23:30:00Z",
};

function sent(patch: Record<string, unknown> = {}): Handler {
  return json(OK, { form: { ...FORM, ...patch } });
}

/** What the form says under `label`; undefined when it has no such line. */
function fact(label: string): string | null | undefined {
  const form = screen.getByRole("region", { name: m.session_form_title() });
  const term = [...form.querySelectorAll("dt")].find(({ textContent }) => textContent === label);
  return term?.nextElementSibling?.textContent;
}

describe("what the client sent before a session, on its page", () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("shows every answer", async () => {
    expect.assertions(5);

    await openSession({ ...reading(), [READ_FORM]: sent() });
    await screen.findByText("Traço fino");

    expect(fact(m.session_form_idea())).toBe("Um feto\nno braço");
    expect(fact(m.inbox_budget())).toBe("Até 250,50\u00A0€");
    expect(fact(m.inbox_size())).toBe("~12,5\u00A0cm");
    expect(fact(m.inbox_zone())).toBe(
      [m.intake_zone_forearm(), m.intake_view_front(), m.intake_side_left()].join(" · "),
    );
    expect(fact(m.session_form_design())).toBe("Traço fino");
  });

  it("says when it was sent, by the studio's clock, that they are of age and accepted the policies", async () => {
    expect.assertions(3);

    await openSession({ ...reading(), [READ_FORM]: sent() });
    await screen.findByText("Traço fino");

    // Half past midnight on the 4th in the studio.
    expect(fact(m.session_form_sent())).toMatch(/4 de janeiro.*00:30/u);
    expect(fact(m.session_form_adult())).toBe(m.inbox_yes());
    expect(fact(m.session_form_policies())).toBe(m.session_form_accepted());
  });

  it("leaves out what they left blank, and policies there were none of", async () => {
    expect.assertions(3);

    await openSession({ ...reading(), [READ_FORM]: sent({ details: {}, policyVersion: 0 }) });
    await screen.findByText(m.session_form_sent());

    expect(fact(m.session_form_idea())).toBeUndefined();
    expect(fact(m.inbox_budget())).toBeUndefined();
    expect(fact(m.session_form_policies())).toBeUndefined();
  });

  it("says that a session to come has none yet", async () => {
    expect.hasAssertions();

    await openSession(reading());

    await expect(screen.findByText(m.session_form_none())).resolves.toBeDefined();
  });

  it.each(["completed", "no_show", "cancelled"] as const)(
    "says nothing of a form never sent once %s",
    async (status) => {
      expect.assertions(2);

      const { seen } = await openSession(reading({ status }));
      await waitFor(() => {
        expect(seen.some(({ key }) => key === READ_FORM)).toBe(true);
      });

      expect(screen.queryByText(m.session_form_title())).toBeNull();
    },
  );

  it("no longer says that the client can fill it in once the session has started", async () => {
    expect.assertions(2);

    const { seen } = await openSession(reading({ startsAt: "2027-01-02T10:00:00Z", endsAt: "2027-01-02T11:00:00Z" }));
    await waitFor(() => {
      expect(seen.some(({ key }) => key === READ_FORM)).toBe(true);
    });

    expect(screen.queryByText(m.session_form_none())).toBeNull();
  });

  it("does not ask for the form of a request, which has none", async () => {
    expect.assertions(1);

    const { seen } = await openSession(reading({ status: "requested", expiresAt: "2027-01-05T10:00:00Z" }));

    expect(seen.some(({ key }) => key === READ_FORM)).toBe(false);
  });

  it("says that it could not be read, and reads it again", async () => {
    expect.hasAssertions();

    let answer: Handler = offline;
    await openSession({ ...reading(), [READ_FORM]: (request) => answer(request) });
    await screen.findByText(m.session_form_failed(), {}, { timeout: 3000 });
    answer = sent();
    press(m.common_retry());

    await expect(screen.findByText("Traço fino")).resolves.toBeDefined();
  });
});
