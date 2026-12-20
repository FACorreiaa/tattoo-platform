// `tier` is `null` in the API's own answers for a client with none.
/* oxlint-disable unicorn/no-null */
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { NO_CONSENTS } from "@/features/consent/consentFixtures.ts";
import { NO_EVENTS, UNSCORED } from "@/features/vip/scoreFixtures.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { empty, json, onceThen, pause, stubApi } from "@/testing/stubApi.ts";

import { ClientDetail } from "./ClientDetail.tsx";
import type { ClientDetail as Detail, MemberRole, StudioMember } from "./clientQueries.ts";
import { formatSpotDates } from "./clientQueries.ts";

const ANA_ID = "00000000-0000-4000-8000-000000000001";
const BEA_ID = "00000000-0000-4000-8000-000000000002";
const OWNER: StudioMember = {
  userId: "10000000-0000-4000-8000-000000000001",
  email: "demo@estudio.test",
  role: "owner",
};
const GUEST: StudioMember = {
  userId: "10000000-0000-4000-8000-000000000003",
  email: "guest@estudio.test",
  role: "guest",
  spot: { startsOn: "2027-01-12", endsOn: "2027-01-20" },
};
const ARTIST: StudioMember = {
  userId: "10000000-0000-4000-8000-000000000002",
  email: "rui@estudio.test",
  role: "artist",
};
const ANA: Detail = {
  id: ANA_ID,
  name: "Ana Sousa",
  email: "ana@example.test",
  phone: "+351912345678",
  instagramHandle: "ana.tattoo",
  locale: "en",
  source: "walk_in",
  createdAt: "2026-12-01T10:00:00Z",
  tier: null,
  referredBy: { id: BEA_ID, name: "Beatriz Lima" },
  artists: [OWNER],
};
const DETAIL = `GET /clients/${ANA_ID}`;
const MEMBERS = "GET /studio/members";
const EVENTS = `GET /clients/${ANA_ID}/events`;
const SCORE = `GET /clients/${ANA_ID}/score`;
const CONSENTS = `GET /clients/${ANA_ID}/consents`;
const INSIGHTS = `GET /clients/${ANA_ID}/insights`;

const sessionLost = vi.fn<() => void>();

/** Every test's page also has the consent and VIP sections; they answer empty unless a test says otherwise. */
function show(routes: Routes, role: MemberRole = "owner"): ReturnType<typeof stubApi> {
  const seen = stubApi({
    [EVENTS]: json(200, NO_EVENTS),
    [SCORE]: json(200, UNSCORED),
    [CONSENTS]: json(200, NO_CONSENTS),
    [INSIGHTS]: json(200, { score: 0, status: "never", consent: "unasked", styles: [], recent: [] }),
    ...routes,
  });
  function Page(): ReactElement {
    return <ClientDetail studioSlug="demo" clientId={ANA_ID} role={role} onSessionLost={sessionLost} />;
  }
  renderRoutes({ "/app/clients/$clientId": Page }, `/app/clients/${ANA_ID}`);
  return seen;
}

describe(ClientDetail, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    sessionLost.mockReset();
  });

  it("shows the contact, the Instagram handle with its @, and the source", async () => {
    expect.assertions(5);

    show({ [DETAIL]: json(200, ANA), [MEMBERS]: json(200, { items: [OWNER, ARTIST, GUEST] }) });

    await expect(screen.findByRole("heading", { level: 1, name: "Ana Sousa" })).resolves.toBeDefined();
    expect(screen.getByText("ana@example.test")).toBeDefined();
    expect(screen.getByText("+351912345678")).toBeDefined();
    expect(screen.getByText("@ana.tattoo")).toBeDefined();
    expect(screen.getByText(m.client_source_walk_in())).toBeDefined();
  });

  it("links the referrer and lists the assigned artists", async () => {
    expect.assertions(2);

    show({ [DETAIL]: json(200, ANA), [MEMBERS]: json(200, { items: [OWNER, ARTIST, GUEST] }) });
    const referrer = await screen.findByRole("link", { name: "Beatriz Lima" });

    expect(referrer.getAttribute("href")).toBe(`/app/clients/${BEA_ID}`);
    expect(screen.getAllByText("demo@estudio.test").length).toBeGreaterThan(0);
  });

  it("hides the assign control from a guest and never asks for the member list", async () => {
    expect.assertions(4);

    const seen = show({ [DETAIL]: json(200, { ...ANA, artists: [GUEST] }) }, "guest");
    await screen.findByRole("heading", { level: 1, name: "Ana Sousa" });

    expect(screen.queryByLabelText(m.client_assign_label())).toBeNull();
    expect(screen.queryByRole("button", { name: m.client_unassign_named({ email: GUEST.email }) })).toBeNull();
    expect(screen.getByText("guest@estudio.test")).toBeDefined();
    expect(seen.filter(({ key }) => key === MEMBERS)).toHaveLength(0);
  });

  it("offers staff the members not yet assigned, with a guest's spot dates", async () => {
    expect.assertions(2);

    show({ [DETAIL]: json(200, ANA), [MEMBERS]: json(200, { items: [OWNER, ARTIST, GUEST] }) });
    const select = await screen.findByLabelText(m.client_assign_label());
    const options = [...select.querySelectorAll("option")].map((option) => option.textContent);

    expect(options).not.toContain(expect.stringContaining(OWNER.email));
    expect(options).toContain(
      `${GUEST.email} (${m.member_guest_spot({ dates: formatSpotDates({ startsOn: "2027-01-12", endsOn: "2027-01-20" }) })})`,
    );
  });

  it("assigns a member and shows them among the artists", async () => {
    expect.assertions(2);

    const seen = show({
      [DETAIL]: onceThen(json(200, ANA), json(200, { ...ANA, artists: [OWNER, GUEST] })),
      [MEMBERS]: json(200, { items: [OWNER, ARTIST, GUEST] }),
      [`PUT /clients/${ANA_ID}/artists/${GUEST.userId}`]: empty(),
    });
    fireEvent.change(await screen.findByLabelText(m.client_assign_label()), { target: { value: GUEST.userId } });
    fireEvent.click(screen.getByRole("button", { name: m.client_assign_submit() }));

    await expect(
      screen.findByRole("button", { name: m.client_unassign_named({ email: GUEST.email }) }),
    ).resolves.toBeDefined();
    expect(seen.filter(({ key }) => key.startsWith("PUT"))).toHaveLength(1);
  });

  it("removes an assigned artist", async () => {
    expect.hasAssertions();

    const seen = show({
      [DETAIL]: onceThen(json(200, ANA), json(200, { ...ANA, artists: [] })),
      [MEMBERS]: json(200, { items: [OWNER, ARTIST, GUEST] }),
      [`DELETE /clients/${ANA_ID}/artists/${OWNER.userId}`]: empty(),
    });
    fireEvent.click(await screen.findByRole("button", { name: m.client_unassign_named({ email: OWNER.email }) }));

    await waitFor(() => {
      expect(seen.filter(({ key }) => key.startsWith("DELETE"))).toHaveLength(1);
    });
  });

  it("switches to the form to edit, and back", async () => {
    expect.assertions(2);

    show({ [DETAIL]: json(200, ANA), [MEMBERS]: json(200, { items: [OWNER] }) });
    fireEvent.click(await screen.findByRole("button", { name: m.client_edit() }));

    expect(screen.getByLabelText(m.client_name_label())).toHaveProperty("value", "Ana Sousa");

    fireEvent.click(screen.getByRole("button", { name: m.common_cancel() }));

    await expect(screen.findByRole("button", { name: m.client_edit() })).resolves.toBeDefined();
  });

  it("moves focus into the form on Editar, and back to Editar on Cancelar", async () => {
    expect.hasAssertions();

    show({ [DETAIL]: json(200, ANA), [MEMBERS]: json(200, { items: [OWNER] }) });
    const edit = await screen.findByRole("button", { name: m.client_edit() });

    // Opening the page does not grab focus.
    expect(document.activeElement).not.toBe(edit);

    fireEvent.click(edit);

    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByLabelText(m.client_name_label()));
    });

    fireEvent.click(screen.getByRole("button", { name: m.common_cancel() }));

    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByRole("button", { name: m.client_edit() }));
    });
  });

  it("puts focus back on Editar after saving", async () => {
    expect.hasAssertions();

    show({
      [DETAIL]: json(200, ANA),
      [MEMBERS]: json(200, { items: [OWNER] }),
      [`PUT /clients/${ANA_ID}`]: json(200, ANA),
    });
    fireEvent.click(await screen.findByRole("button", { name: m.client_edit() }));
    fireEvent.click(screen.getByRole("button", { name: m.client_save() }));

    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByRole("button", { name: m.client_edit() }));
    });
  });

  it("leaves a studio switched in another tab to the console: no message of its own on assign", async () => {
    expect.hasAssertions();

    const seen = show({
      [DETAIL]: json(200, ANA),
      [MEMBERS]: json(200, { items: [OWNER, ARTIST, GUEST] }),
      [`PUT /clients/${ANA_ID}/artists/${GUEST.userId}`]: json(409, { code: "studio_changed", message: "x" }),
    });
    fireEvent.change(await screen.findByLabelText(m.client_assign_label()), { target: { value: GUEST.userId } });
    fireEvent.click(screen.getByRole("button", { name: m.client_assign_submit() }));

    await waitFor(() => {
      expect(seen.filter(({ key }) => key.startsWith("PUT"))).toHaveLength(1);
    });
    await waitFor(() => {
      expect(screen.getByRole("button", { name: m.client_assign_submit() }).getAttribute("aria-busy")).toBeNull();
    });

    expect(screen.queryByText(m.client_assign_failed())).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("leaves a studio switched in another tab to the console: no message of its own on a read", async () => {
    expect.hasAssertions();

    const seen = show({
      [DETAIL]: json(200, ANA),
      [MEMBERS]: json(409, { code: "studio_changed", message: "x" }),
    });
    await screen.findByRole("heading", { level: 1, name: "Ana Sousa" });
    await waitFor(() => {
      expect(seen.filter(({ key }) => key === MEMBERS)).toHaveLength(1);
    });
    // Let the refused read settle into the page.
    await pause(50);

    expect(screen.queryByText(m.client_members_failed())).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("shows nothing of its own when the client read is answered studio_changed", async () => {
    expect.hasAssertions();

    const seen = show({ [DETAIL]: json(409, { code: "studio_changed", message: "x" }) });
    await waitFor(() => {
      expect(seen.filter(({ key }) => key === DETAIL)).toHaveLength(1);
    });
    // Let the refused read settle into the page.
    await pause(50);

    expect(screen.queryByText(m.client_failed())).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
    expect(sessionLost).not.toHaveBeenCalled();
  });

  it("says when the client does not exist or is not visible", async () => {
    expect.assertions(1);

    show({ [DETAIL]: json(404, { code: "client_not_found", message: "x" }) });

    await expect(screen.findByText(m.client_not_found())).resolves.toBeDefined();
  });

  it("says a guest's spot is not active and rechecks the session once, so the console can close", async () => {
    expect.hasAssertions();

    show({ [DETAIL]: json(403, { code: "guest_spot_inactive", message: "x" }) }, "guest");

    await expect(screen.findByText(m.guest_spot_inactive())).resolves.toBeDefined();

    await waitFor(() => {
      expect(sessionLost).toHaveBeenCalledTimes(1);
    });
  });

  it("rechecks the session on a 403 no_active_studio", async () => {
    expect.hasAssertions();

    show({ [DETAIL]: json(403, { code: "no_active_studio", message: "x" }) });

    await waitFor(() => {
      expect(sessionLost).toHaveBeenCalledTimes(1);
    });
  });
});
