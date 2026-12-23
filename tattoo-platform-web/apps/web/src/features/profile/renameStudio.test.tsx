import { fireEvent, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderConsole, resetConsole } from "@/testing/console.tsx";
import { sessionAs } from "@/testing/session.tsx";
import type { Handler, SeenRequest } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

import { StudioProfilePage } from "./StudioProfilePage.tsx";

const OK = 200;
const REFUSED = 422;
const TOO_LONG = 81;
const PROFILE = { bio: "Linha fina.", links: [] };
const SAVE_KEY = "PUT /studio/profile";
const { me } = sessionAs("owner");
const OLD_NAME = me.activeTenant?.name ?? "";
const NEW_NAME = "Casa Negra";

/** The owner's studio page in the real console, its name field ready. */
async function openPage(save: Handler): Promise<{ seen: SeenRequest[]; field: HTMLElement }> {
  const seen = stubApi({
    "GET /me": json(OK, me),
    "GET /studio/profile": json(OK, PROFILE),
    [SAVE_KEY]: save,
  });
  renderConsole(StudioProfilePage);
  return { seen, field: await screen.findByLabelText(m.profile_name_label()) };
}

function type(field: HTMLElement, value: string): void {
  fireEvent.change(field, { target: { value } });
}

function pressSave(): void {
  fireEvent.click(screen.getByRole("button", { name: m.profile_save() }));
}

function saves(seen: readonly SeenRequest[]): unknown[] {
  return seen.filter(({ key }) => key === SAVE_KEY).map(({ body }) => body);
}

describe("renaming the studio", () => {
  afterEach(resetConsole);

  it("sends the new name, then shows it in the console without losing the form", async () => {
    expect.assertions(5);

    const { seen, field } = await openPage(json(OK, PROFILE));
    type(field, `  ${NEW_NAME} `);
    pressSave();
    await screen.findByText(m.profile_saved());

    expect(saves(seen)).toStrictEqual([expect.objectContaining({ name: NEW_NAME, bio: PROFILE.bio })]);
    expect(screen.getAllByText(NEW_NAME).length).toBeGreaterThan(0);
    expect(screen.queryByText(OLD_NAME)).toBeNull();
    expect(document.title).toContain(NEW_NAME);
    expect(field.isConnected).toBe(true);
  });

  it("leaves the name out of a save that did not change it", async () => {
    expect.assertions(2);

    const { seen } = await openPage(json(OK, PROFILE));
    pressSave();
    await screen.findByText(m.profile_saved());

    expect(saves(seen)).toHaveLength(1);
    expect(saves(seen)[0]).not.toHaveProperty("name");
  });

  it.each(["   ", "a".repeat(TOO_LONG)])("refuses %j next to the field, without a request", async (bad) => {
    expect.assertions(3);

    const { seen, field } = await openPage(json(OK, PROFILE));
    type(field, bad);
    pressSave();
    await screen.findByText(m.profile_error_name());

    expect(field.getAttribute("aria-invalid")).toBe("true");
    expect(saves(seen)).toStrictEqual([]);
    expect(screen.queryByText(m.profile_saved())).toBeNull();
  });

  it("says the API's refusal next to the field and keeps the old name elsewhere", async () => {
    expect.assertions(2);

    const { field } = await openPage(json(REFUSED, { code: "invalid_name", message: "no" }));
    type(field, NEW_NAME);
    pressSave();
    await screen.findByText(m.profile_error_name());

    expect(field.getAttribute("aria-invalid")).toBe("true");
    expect(document.title).toContain(OLD_NAME);
  });
});
