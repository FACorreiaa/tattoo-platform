import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { json, onceThen, pause } from "@/testing/stubApi.ts";

import { BLACK, CATALOGUE, FINE, REAL, STYLE_GROUP, TRIBAL } from "./stylesFixtures.ts";
import { activeNames, LIST, section, sent, show, withStyles } from "./stylesHarness.tsx";
import { StylesPage } from "./StylesPage.tsx";
import type { Style } from "./stylesQueries.ts";

const CREATE = "POST /styles";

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
        groupId: STYLE_GROUP.id,
      };
      const after = withStyles([FINE, BLACK, REAL, added, TRIBAL]);
      const seen = show("owner", {
        [LIST]: onceThen(json(200, CATALOGUE), json(200, after)),
        [CREATE]: json(201, added),
      });
      const own = within(await section(STYLE_GROUP.name));
      const field = own.getByLabelText(m.styles_add_label());
      fireEvent.change(field, { target: { value: "  Aguarela " } });
      fireEvent.click(own.getByRole("button", { name: m.styles_add() }));

      await waitFor(async () => {
        await expect(activeNames()).resolves.toStrictEqual(["Fine line", "Blackwork", "Realismo", "Aguarela"]);
      });

      expect(sent(seen, "POST")).toStrictEqual([{ key: CREATE, body: { name: "Aguarela", groupId: STYLE_GROUP.id } }]);
      // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- a labelled text field is an input
      expect((field as HTMLInputElement).value).toBe("");
    });

    it("refuses an empty or too long name without asking the API", async () => {
      expect.assertions(3);

      const seen = show("owner");
      const own = within(await section(STYLE_GROUP.name));
      const field = own.getByLabelText(m.styles_add_label());
      fireEvent.click(own.getByRole("button", { name: m.styles_add() }));

      await expect(screen.findByText(m.styles_error_name())).resolves.toBeDefined();

      fireEvent.change(field, { target: { value: "x".repeat(41) } });
      fireEvent.click(own.getByRole("button", { name: m.styles_add() }));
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
      const own = within(await section(STYLE_GROUP.name));
      fireEvent.change(own.getByLabelText(m.styles_add_label()), { target: { value: "Fine line" } });
      fireEvent.click(own.getByRole("button", { name: m.styles_add() }));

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

    show("owner", { [LIST]: json(200, { items: [], ungrouped: [] }) });

    await expect(screen.findByText(m.styles_empty())).resolves.toBeDefined();
  });
});
