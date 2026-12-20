import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { useMemo } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { ActiveSessionContext } from "@/features/session/activeSession.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { json, onceThen, pause, stubApi } from "@/testing/stubApi.ts";

import { ALL, BLACK, FINE, REAL, sessionAs, TRIBAL } from "./stylesFixtures.ts";
import { StylesPage } from "./StylesPage.tsx";
import type { Style } from "./stylesQueries.ts";

const LIST = "GET /styles";
const CREATE = "POST /styles";

function show(role: Parameters<typeof sessionAs>[0], routes: Routes = {}): ReturnType<typeof stubApi> {
  const seen = stubApi({ [LIST]: json(200, { items: ALL }), ...routes });
  function Page(): ReactElement {
    const session = useMemo(() => sessionAs(role), []);
    return (
      <ActiveSessionContext value={session}>
        <StylesPage />
      </ActiveSessionContext>
    );
  }
  renderRoutes({ "/app/styles": Page }, "/app/styles");
  return seen;
}

/** The names in the active list, top to bottom. */
async function activeNames(): Promise<(string | null)[]> {
  const list = await screen.findByRole("list", { name: m.styles_list_label() });
  return within(list)
    .getAllByRole("listitem")
    .map((row) => within(row).getByTestId("style-name").textContent);
}

function sent(seen: ReturnType<typeof stubApi>, method: string): { key: string; body: unknown }[] {
  return seen.filter(({ key }) => key.startsWith(method)).map(({ key, body }) => ({ key, body }));
}

describe(StylesPage, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  describe("for the owner", () => {
    it("lists the active styles in order and the archived ones apart, asking for both", async () => {
      expect.assertions(4);

      const seen = show("owner");

      await expect(activeNames()).resolves.toStrictEqual(["Fine line", "Blackwork", "Realismo"]);

      const archived = screen.getByRole("list", { name: m.styles_archived_title() });

      expect(within(archived).getByText("Tribal")).toBeDefined();
      expect(seen.find(({ key }) => key === LIST)?.query).toBe("?archived=true");
      expect(screen.queryByText(m.styles_read_only())).toBeNull();
    });

    it("adds a style by its trimmed name, clears the field and reads the list again", async () => {
      expect.hasAssertions();

      const added: Style = {
        id: "60000000-0000-4000-8000-000000000005",
        name: "Aguarela",
        position: 3,
        archived: false,
      };
      const seen = show("owner", {
        [LIST]: onceThen(json(200, { items: ALL }), json(200, { items: [FINE, BLACK, REAL, added, TRIBAL] })),
        [CREATE]: json(201, added),
      });
      const field = await screen.findByLabelText(m.styles_add_label());
      fireEvent.change(field, { target: { value: "  Aguarela " } });
      fireEvent.click(screen.getByRole("button", { name: m.styles_add() }));

      await waitFor(async () => {
        await expect(activeNames()).resolves.toStrictEqual(["Fine line", "Blackwork", "Realismo", "Aguarela"]);
      });

      expect(sent(seen, "POST")).toStrictEqual([{ key: CREATE, body: { name: "Aguarela" } }]);
      // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- a labelled text field is an input
      expect((field as HTMLInputElement).value).toBe("");
    });

    it("refuses an empty or too long name without asking the API", async () => {
      expect.assertions(3);

      const seen = show("owner");
      const field = await screen.findByLabelText(m.styles_add_label());
      fireEvent.click(screen.getByRole("button", { name: m.styles_add() }));

      await expect(screen.findByText(m.styles_error_name())).resolves.toBeDefined();

      fireEvent.change(field, { target: { value: "x".repeat(41) } });
      fireEvent.click(screen.getByRole("button", { name: m.styles_add() }));
      await pause(50);

      expect(screen.getByText(m.styles_error_name())).toBeDefined();
      expect(sent(seen, "POST")).toStrictEqual([]);
    });

    it.each([
      ["style_name_taken", () => m.styles_error_taken()],
      ["too_many_styles", () => m.styles_error_too_many()],
      ["invalid_style_name", () => m.styles_error_name()],
    ])("says why the API refused a new style (%s)", async (code, message) => {
      expect.assertions(1);

      show("owner", { [CREATE]: json(422, { code, message: code }) });
      fireEvent.change(await screen.findByLabelText(m.styles_add_label()), { target: { value: "Fine line" } });
      fireEvent.click(screen.getByRole("button", { name: m.styles_add() }));

      await expect(screen.findByText(message())).resolves.toBeDefined();
    });
  });

  describe("for an artist", () => {
    it("shows the styles to read, with no way to change them", async () => {
      expect.assertions(5);

      show("artist");

      await expect(activeNames()).resolves.toStrictEqual(["Fine line", "Blackwork", "Realismo"]);
      expect(screen.getByText(m.styles_read_only())).toBeDefined();
      expect(screen.queryByLabelText(m.styles_add_label())).toBeNull();
      expect(screen.queryAllByRole("button")).toStrictEqual([]);

      const archived = screen.getByRole("list", { name: m.styles_archived_title() });

      expect(within(archived).getByText("Tribal")).toBeDefined();
    });
  });

  describe("for a guest", () => {
    it("says the area is not theirs and asks the API for nothing", async () => {
      expect.assertions(3);

      const seen = show("guest");

      await expect(screen.findByText(m.forbidden_for_guest())).resolves.toBeDefined();
      expect(screen.getByRole("heading", { level: 1, name: m.styles_title() })).toBeDefined();

      await pause(50);

      expect(seen).toStrictEqual([]);
    });
  });

  it("says the styles could not be loaded", async () => {
    expect.assertions(1);

    show("owner", { [LIST]: json(403, { code: "forbidden_for_guest", message: "no" }) });

    await expect(screen.findByRole("alert")).resolves.toBeDefined();
  });

  it("says there are none yet", async () => {
    expect.assertions(1);

    show("owner", { [LIST]: json(200, { items: [] }) });

    await expect(screen.findByText(m.styles_empty())).resolves.toBeDefined();
  });
});
