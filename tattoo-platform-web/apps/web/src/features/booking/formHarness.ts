import { fireEvent, screen } from "@testing-library/react";
import type { components } from "@tp/api-client";

import { m } from "@/paraglide/messages.js";
import type { Handler, Routes, SeenRequest } from "@/testing/stubApi.ts";
import { json } from "@/testing/stubApi.ts";

import { POLICIES } from "./bookingFixtures.ts";
import { appointment, choose, FORM_READ, FORM_SEND, MANAGE, openLink, press } from "./bookingHarness.ts";

// A session's private link with its form, on the harness of the booking pages.

type PublicForm = components["schemas"]["PublicForm"];

const OK = 200;
/** What the request said, which the form starts with. */
const LENT: PublicForm = {
  state: "open",
  policyVersion: 3,
  policies: POLICIES,
  details: {
    idea: "Um feto no braço",
    budgetCents: 25_050,
    widthCm: 12.5,
    placement: { view: "front", zone: "forearm", side: "left" },
  },
};
const { policies: _policies, ...UNRULED } = { ...LENT, policyVersion: 0, details: {} };

function form(patch: Partial<PublicForm> = {}): Handler {
  return json(OK, { ...LENT, ...patch });
}

/** Opens the link of a confirmed session, and its form. */
async function openForm(routes: Routes = {}): Promise<SeenRequest[]> {
  const seen = await openLink({
    [MANAGE]: appointment({ status: "confirmed", form: "open" }),
    [FORM_READ]: form(),
    [FORM_SEND]: form({ state: "submitted" }),
    ...routes,
  });
  await press(m.form_open());
  return seen;
}

function sent(seen: readonly SeenRequest[]): unknown[] {
  return seen.filter(({ key }) => key === FORM_SEND).map(({ body }) => body);
}

function acceptBox(): HTMLElement | null {
  return screen.queryByRole("checkbox", { name: m.form_policies_accept() });
}

function accept(): void {
  fireEvent.click(screen.getByRole("checkbox", { name: m.form_policies_accept() }));
}

function ofAge(): void {
  choose(m.form_adult_label(), m.form_yes());
}

/** The form of a studio with no policies, for a session that no request led to. */
function bare(): Handler {
  return json(OK, UNRULED);
}

export { accept, acceptBox, bare, form, LENT, ofAge, openForm, sent, UNRULED };
