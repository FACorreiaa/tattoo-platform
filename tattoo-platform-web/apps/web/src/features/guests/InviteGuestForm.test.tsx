import { cleanup, fireEvent, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { quietSelection, typeDate } from "@/testing/dateField.ts";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Handler } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

import { InviteGuestForm } from "./InviteGuestForm.tsx";

const INVITE = "POST /guest-spots";
const SPOT = {
  id: "20000000-0000-4000-8000-000000000001",
  userId: "10000000-0000-4000-8000-000000000001",
  guestName: "Rita Lopes",
  email: "rita@guest.test",
  startsOn: "2027-01-12",
  endsOn: "2027-01-20",
  status: "invited",
  announce: true,
  access: "upcoming",
};

function Page(): ReactElement {
  return <InviteGuestForm studioSlug="demo" />;
}

function show(invite: Handler): ReturnType<typeof stubApi> {
  const seen = stubApi({ [INVITE]: invite });
  renderRoutes({ "/app/guests": Page }, "/app/guests");
  return seen;
}

async function fill(): Promise<void> {
  fireEvent.change(await screen.findByLabelText(m.invite_email_label()), { target: { value: "rita@guest.test" } });
  fireEvent.change(screen.getByLabelText(m.invite_name_label()), { target: { value: "Rita Lopes" } });
  typeDate(screen.getByRole("group", { name: m.invite_starts_label() }), "2027-01-12");
  typeDate(screen.getByRole("group", { name: m.invite_ends_label() }), "2027-01-20");
}

function submit(): void {
  fireEvent.click(screen.getByRole("button", { name: m.invite_submit() }));
}

describe(InviteGuestForm, () => {
  beforeEach(quietSelection);

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("invites with the email, name, days and announce choice, and says the email went out", async () => {
    expect.assertions(2);

    const seen = show(json(201, { spot: SPOT, emailSent: true }));
    await fill();
    fireEvent.click(screen.getByRole("checkbox", { name: m.invite_announce_label() }));
    submit();

    await expect(screen.findByText(m.invite_sent({ email: "rita@guest.test" }))).resolves.toBeDefined();
    expect(seen.find(({ key }) => key === INVITE)?.body).toStrictEqual({
      email: "rita@guest.test",
      guestName: "Rita Lopes",
      startsOn: "2027-01-12",
      endsOn: "2027-01-20",
      announce: true,
    });
  });

  it("gives the sign-in link to copy when the email could not be sent", async () => {
    expect.assertions(2);

    show(json(201, { spot: SPOT, emailSent: false }));
    await fill();
    submit();

    await expect(screen.findByText(m.invite_email_failed({ email: "rita@guest.test" }))).resolves.toBeDefined();
    expect(screen.getByLabelText(m.invite_link_label())).toHaveProperty("value", `${globalThis.location.origin}/login`);
  });

  it("asks for both days before sending anything", async () => {
    expect.assertions(2);

    const seen = show(json(201, { spot: SPOT, emailSent: true }));
    fireEvent.change(await screen.findByLabelText(m.invite_email_label()), { target: { value: "rita@guest.test" } });
    fireEvent.change(screen.getByLabelText(m.invite_name_label()), { target: { value: "Rita Lopes" } });
    submit();

    await expect(screen.findByText(m.invite_dates_required())).resolves.toBeDefined();
    expect(seen.map(({ key }) => key)).not.toContain(INVITE);
  });

  it.each([
    [422, "invalid_dates", () => m.invite_invalid_dates()],
    [422, "invalid_email", () => m.login_email_invalid()],
    [422, "invalid_guest_name", () => m.invite_invalid_name()],
    [409, "already_member", () => m.invite_already_member()],
  ])("says what is wrong when the API answers %i %s", async (status, code, message) => {
    expect.assertions(1);

    show(json(status, { code, message: "x" }));
    await fill();
    submit();

    await expect(screen.findByText(message())).resolves.toBeDefined();
  });
});
