// `tier` is `null` in the API's own answers for a client with none.
/* oxlint-disable unicorn/no-null */
import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { ConsoleLayout } from "@/features/session/ConsoleLayout.tsx";
import { queryClient } from "@/features/session/queryClient.ts";
import { m } from "@/paraglide/messages.js";
import { renderNested, renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { held, json, onceThen, stubApi } from "@/testing/stubApi.ts";

import { ClientForm } from "./ClientForm.tsx";
import type { ClientDetail } from "./clientQueries.ts";

const ANA_ID = "00000000-0000-4000-8000-000000000001";
const BEA_ID = "00000000-0000-4000-8000-000000000002";
const CREATED = { id: ANA_ID, name: "Ana Sousa", createdAt: "2026-12-01T10:00:00Z", tier: null };
const ANA: ClientDetail = {
  id: ANA_ID,
  name: "Ana Sousa",
  email: "ana@example.test",
  phone: "+351912345678",
  instagramHandle: "ana.tattoo",
  locale: "en",
  source: "referral",
  createdAt: "2026-12-01T10:00:00Z",
  tier: null,
  referredBy: { id: BEA_ID, name: "Beatriz Lima" },
  artists: [],
};

const DEMO = { slug: "demo", name: "Estúdio Tinta Demo", defaultLocale: "pt-PT" };
const ME = {
  email: "demo@estudio.test",
  // oxlint-disable-next-line unicorn/no-null -- the API's own "unset"
  locale: null,
  activeTenant: DEMO,
  activeTenantId: "7e6a09bb-d4bd-4bf7-8d18-075bc5e5c6fa",
  memberships: [{ tenant: DEMO, role: "owner" }],
  uploadsAvailable: true,
};

const saved = vi.fn<(client: unknown) => void>();
const sessionLost = vi.fn<() => void>();

function show(routes: Routes, client?: ClientDetail): ReturnType<typeof stubApi> {
  const seen = stubApi(routes);
  function Form(): ReactElement {
    return <ClientForm studioSlug="demo" client={client} onSaved={saved} onSessionLost={sessionLost} />;
  }
  renderRoutes({ "/": Form }, "/");
  return seen;
}

async function type(label: string, value: string): Promise<void> {
  fireEvent.change(await screen.findByLabelText(label), { target: { value } });
}

function submit(name = m.client_create()): void {
  fireEvent.click(screen.getByRole("button", { name }));
}

function posts(seen: ReturnType<typeof stubApi>): unknown[] {
  return seen.filter(({ key }) => key === "POST /clients").map(({ body }) => body);
}

describe(ClientForm, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    saved.mockReset();
    sessionLost.mockReset();
    queryClient.clear();
  });

  it("leaves a studio switched in another tab to the console: /me is rechecked and the notice is the one message", async () => {
    expect.hasAssertions();

    // /me answers the same studio again, so the form stays mounted and an inline copy would still show.
    // The recheck is held, so the notice can be seen before /me answers and clears it.
    const recheck = held();
    const seen = stubApi({
      "GET /me": onceThen(json(200, ME), recheck.handler),
      "POST /clients": json(409, { code: "studio_changed", message: "x" }),
    });
    function Page(): ReactElement {
      return <ClientForm studioSlug="demo" onSaved={saved} onSessionLost={sessionLost} />;
    }
    renderNested(ConsoleLayout, Page);
    await type(m.client_name_label(), "Ana Sousa");
    submit();

    await waitFor(() => {
      expect(seen.filter(({ key }) => key === "GET /me")).toHaveLength(2);
    });

    expect(screen.getAllByText(m.studio_changed())).toHaveLength(1);
    expect(screen.queryByRole("alert")).toBeNull();

    recheck.release(Response.json(ME));

    await waitFor(() => {
      expect(screen.queryByText(m.studio_changed())).toBeNull();
    });

    expect(screen.getByLabelText(m.client_name_label())).toHaveProperty("value", "Ana Sousa");
    expect(saved).not.toHaveBeenCalled();
  });

  it("requires a name and sends nothing without one", async () => {
    expect.assertions(3);

    const seen = show({ "POST /clients": json(201, CREATED) });
    await screen.findByLabelText(m.client_name_label());
    submit();

    await expect(screen.findByText(m.client_name_required())).resolves.toBeDefined();
    expect(screen.getByLabelText(m.client_name_label()).getAttribute("aria-invalid")).toBe("true");
    expect(posts(seen)).toHaveLength(0);
  });

  it("prefills the phone with +351 and sends no phone when only the prefix is left", async () => {
    expect.hasAssertions();

    const seen = show({ "POST /clients": json(201, CREATED) });

    await expect(screen.findByLabelText(m.client_phone_label())).resolves.toHaveProperty("value", "+351 ");

    await type(m.client_name_label(), "Ana Sousa");
    submit();

    await waitFor(() => {
      expect(posts(seen)).toStrictEqual([{ name: "Ana Sousa" }]);
    });
  });

  it("sends what was typed, untouched: the server normalises it", async () => {
    expect.hasAssertions();

    const seen = show({ "POST /clients": json(201, CREATED) });
    await type(m.client_name_label(), " Ana Sousa ");
    // An email input drops surrounding spaces itself (HTML value sanitisation); the case is the server's job.
    await type(m.client_email_label(), "Ana@Example.COM");
    await type(m.client_phone_label(), "+351 912 345 678");
    await type(m.client_instagram_label(), "@Ana.Tattoo");
    fireEvent.change(screen.getByLabelText(m.client_locale_label()), { target: { value: "en" } });
    fireEvent.change(screen.getByLabelText(m.client_source_label()), { target: { value: "walk_in" } });
    submit();

    await waitFor(() => {
      expect(saved).toHaveBeenCalledWith(CREATED);
    });

    expect(posts(seen)).toStrictEqual([
      {
        name: " Ana Sousa ",
        email: "Ana@Example.COM",
        phone: "+351 912 345 678",
        instagramHandle: "@Ana.Tattoo",
        locale: "en",
        source: "walk_in",
      },
    ]);
  });

  it.each([
    ["invalid_name", () => m.client_name_label(), () => m.client_name_invalid()],
    ["invalid_email", () => m.client_email_label(), () => m.client_email_invalid()],
    ["invalid_phone", () => m.client_phone_label(), () => m.client_phone_invalid()],
    ["invalid_instagram", () => m.client_instagram_label(), () => m.client_instagram_invalid()],
    ["invalid_locale", () => m.client_locale_label(), () => m.client_locale_invalid()],
    ["invalid_source", () => m.client_source_label(), () => m.client_source_invalid()],
    ["invalid_referrer", () => m.client_referrer_label(), () => m.client_referrer_invalid()],
    ["unknown_referrer", () => m.client_referrer_label(), () => m.client_referrer_invalid()],
  ])("puts the server's %s on its field, from the code alone", async (code, label, message) => {
    expect.assertions(2);

    // The message is for people and says nothing the form reads.
    show({ "POST /clients": json(422, { code, message: "x" }) });
    await type(m.client_name_label(), "Ana Sousa");
    submit();

    await expect(screen.findByText(message())).resolves.toBeDefined();
    expect(screen.getByLabelText(label()).getAttribute("aria-invalid")).toBe("true");
  });

  it("does not read a field from the message of an unknown code", async () => {
    expect.assertions(2);

    show({ "POST /clients": json(422, { code: "invalid_field", message: "invalid field: phone" }) });
    await type(m.client_name_label(), "Ana Sousa");
    submit();

    await expect(screen.findByText(m.client_save_failed())).resolves.toBeDefined();
    expect(screen.getByLabelText(m.client_phone_label()).hasAttribute("aria-invalid")).toBe(false);
  });

  it("says on the email field that another client has it", async () => {
    expect.assertions(2);

    show({ "POST /clients": json(409, { code: "client_email_taken", message: "x" }) });
    await type(m.client_name_label(), "Ana Sousa");
    await type(m.client_email_label(), "ana@example.test");
    submit();

    await expect(screen.findByText(m.client_email_taken())).resolves.toBeDefined();
    expect(screen.getByLabelText(m.client_email_label()).getAttribute("aria-invalid")).toBe("true");
  });

  it("says a guest's spot is not active, and rechecks the session once so the console can close", async () => {
    expect.hasAssertions();

    show({ "POST /clients": json(403, { code: "guest_spot_inactive", message: "x" }) });
    await type(m.client_name_label(), "Ana Sousa");
    submit();

    await expect(screen.findByText(m.guest_spot_inactive())).resolves.toBeDefined();

    await waitFor(() => {
      expect(sessionLost).toHaveBeenCalledTimes(1);
    });
  });

  it("rechecks the session when it is gone", async () => {
    expect.hasAssertions();

    show({ "POST /clients": json(401, { code: "unauthenticated", message: "x" }) });
    await type(m.client_name_label(), "Ana Sousa");
    submit();

    await waitFor(() => {
      expect(sessionLost).toHaveBeenCalledTimes(1);
    });
  });

  it("picks the referrer from the studio's clients, searching as it is typed", async () => {
    expect.hasAssertions();

    const seen = show({
      "GET /clients": json(200, {
        items: [{ id: BEA_ID, name: "Beatriz Lima", createdAt: CREATED.createdAt, tier: null }],
        total: 1,
      }),
      "POST /clients": json(201, CREATED),
    });
    await type(m.client_name_label(), "Ana Sousa");
    const referrer = screen.getByRole("combobox", { name: m.client_referrer_label() });
    act(() => {
      referrer.focus();
    });
    fireEvent.change(referrer, { target: { value: "bea" } });
    fireEvent.click(await screen.findByRole("option", { name: "Beatriz Lima" }));
    submit();

    await waitFor(() => {
      expect(posts(seen)).toStrictEqual([{ name: "Ana Sousa", referredBy: BEA_ID }]);
    });

    expect(seen.map(({ key, query }) => `${key}${query}`)).toContain("GET /clients?q=bea");
  });

  it("resends every field on edit, the referrer included, because PUT replaces the client", async () => {
    expect.hasAssertions();

    const seen = show({ [`PUT /clients/${ANA_ID}`]: json(200, CREATED) }, ANA);
    await type(m.client_instagram_label(), "@ana.ink");
    submit(m.client_save());

    await waitFor(() => {
      expect(seen.filter(({ key }) => key.startsWith("PUT")).map(({ body }) => body)).toStrictEqual([
        {
          name: "Ana Sousa",
          email: "ana@example.test",
          phone: "+351912345678",
          instagramHandle: "@ana.ink",
          locale: "en",
          source: "referral",
          referredBy: BEA_ID,
        },
      ]);
    });
  });

  it("shows a stored Instagram handle with its @ when editing", async () => {
    expect.assertions(1);

    show({}, ANA);

    await expect(screen.findByLabelText(m.client_instagram_label())).resolves.toHaveProperty("value", "@ana.tattoo");
  });
});
