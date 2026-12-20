import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { useMemo } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { ActiveSessionContext } from "@/features/session/activeSession.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { json, onceThen, stubApi } from "@/testing/stubApi.ts";

import { ALL, BLACK, FINE, REAL, sessionAs, TRIBAL } from "./stylesFixtures.ts";
import { StylesPage } from "./StylesPage.tsx";
import type { Style } from "./stylesQueries.ts";

const LIST = "GET /styles";

function patch(style: Style): string {
  return `PATCH /styles/${style.id}`;
}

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

describe("the owner's styles", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("moves a style down by swapping positions, and shows the new order at once", async () => {
    expect.hasAssertions();

    const seen = show("owner", {
      [patch(FINE)]: json(200, { ...FINE, position: 1 }),
      [patch(BLACK)]: json(200, { ...BLACK, position: 0 }),
      [LIST]: onceThen(
        json(200, { items: ALL }),
        json(200, { items: [{ ...BLACK, position: 0 }, { ...FINE, position: 1 }, REAL, TRIBAL] }),
      ),
    });
    fireEvent.click(await screen.findByRole("button", { name: m.styles_move_down({ name: "Fine line" }) }));

    await expect(activeNames()).resolves.toStrictEqual(["Blackwork", "Fine line", "Realismo"]);

    await waitFor(() => {
      expect(sent(seen, "PATCH")).toHaveLength(2);
    });

    expect(sent(seen, "PATCH")).toStrictEqual(
      expect.arrayContaining([
        { key: patch(BLACK), body: { position: 0 } },
        { key: patch(FINE), body: { position: 1 } },
      ]),
    );
    expect(screen.getByText(m.styles_moved({ name: "Fine line", position: "2", total: "3" }))).toBeDefined();
  });

  it("renumbers every style out of place when positions tie", async () => {
    expect.hasAssertions();

    const tied = [
      { ...FINE, position: 0 },
      { ...BLACK, position: 0 },
      { ...REAL, position: 5 },
    ];
    const seen = show("owner", {
      [LIST]: json(200, { items: tied }),
      [patch(FINE)]: json(200, FINE),
      [patch(BLACK)]: json(200, BLACK),
      [patch(REAL)]: json(200, REAL),
    });
    fireEvent.click(await screen.findByRole("button", { name: m.styles_move_up({ name: "Realismo" }) }));

    await waitFor(() => {
      expect(sent(seen, "PATCH")).toHaveLength(2);
    });

    // Fine line stays first at 0; Realismo takes 1 and Blackwork 2.
    expect(sent(seen, "PATCH")).toStrictEqual(
      expect.arrayContaining([
        { key: patch(REAL), body: { position: 1 } },
        { key: patch(BLACK), body: { position: 2 } },
      ]),
    );
  });

  it("cannot move the first style up or the last one down", async () => {
    expect.assertions(4);

    show("owner");
    const up = await screen.findByRole("button", { name: m.styles_move_up({ name: "Fine line" }) });

    expect(up.hasAttribute("disabled")).toBe(true);
    expect(
      screen.getByRole("button", { name: m.styles_move_down({ name: "Realismo" }) }).hasAttribute("disabled"),
    ).toBe(true);
    expect(
      screen.getByRole("button", { name: m.styles_move_down({ name: "Fine line" }) }).hasAttribute("disabled"),
    ).toBe(false);
    expect(screen.getByRole("button", { name: m.styles_move_up({ name: "Realismo" }) }).hasAttribute("disabled")).toBe(
      false,
    );
  });

  it("keeps focus on the style that moved, on its other arrow when it reaches an end", async () => {
    expect.hasAssertions();

    const swapped = [{ ...BLACK, position: 0 }, { ...FINE, position: 1 }, REAL, TRIBAL];
    show("owner", {
      [patch(FINE)]: json(200, FINE),
      [patch(BLACK)]: json(200, BLACK),
      [LIST]: onceThen(json(200, { items: ALL }), json(200, { items: swapped })),
    });
    const up = await screen.findByRole("button", { name: m.styles_move_up({ name: "Blackwork" }) });
    up.focus();
    fireEvent.click(up);

    await waitFor(() => {
      expect(document.activeElement).toBe(
        screen.getByRole("button", { name: m.styles_move_down({ name: "Blackwork" }) }),
      );
    });
  });

  it("puts the order back and says so when a move fails", async () => {
    expect.assertions(2);

    show("owner", {
      [patch(FINE)]: json(404, { code: "style_not_found", message: "gone" }),
      [patch(BLACK)]: json(200, BLACK),
    });
    fireEvent.click(await screen.findByRole("button", { name: m.styles_move_down({ name: "Fine line" }) }));

    await expect(screen.findByText(m.styles_error_not_found())).resolves.toBeDefined();
    await expect(activeNames()).resolves.toStrictEqual(["Fine line", "Blackwork", "Realismo"]);
  });

  it("renames a style in a dialog", async () => {
    expect.hasAssertions();

    const seen = show("owner", { [patch(BLACK)]: json(200, { ...BLACK, name: "Blackwork fino" }) });
    fireEvent.click(await screen.findByRole("button", { name: m.styles_rename({ name: "Blackwork" }) }));
    const dialog = await screen.findByRole("dialog", { name: m.styles_rename({ name: "Blackwork" }) });
    const field = within(dialog).getByLabelText(m.styles_rename_label());

    // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- a labelled text field is an input
    expect((field as HTMLInputElement).value).toBe("Blackwork");

    fireEvent.change(field, { target: { value: "Blackwork fino" } });
    fireEvent.click(within(dialog).getByRole("button", { name: m.styles_save() }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    expect(sent(seen, "PATCH")).toStrictEqual([{ key: patch(BLACK), body: { name: "Blackwork fino" } }]);
  });

  it("keeps the rename dialog open and says why a name was refused", async () => {
    expect.assertions(1);

    show("owner", { [patch(BLACK)]: json(422, { code: "style_name_taken", message: "taken" }) });
    fireEvent.click(await screen.findByRole("button", { name: m.styles_rename({ name: "Blackwork" }) }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.change(within(dialog).getByLabelText(m.styles_rename_label()), { target: { value: "Fine line" } });
    fireEvent.click(within(dialog).getByRole("button", { name: m.styles_save() }));

    await expect(within(dialog).findByText(m.styles_error_taken())).resolves.toBeDefined();
  });

  it("archives a style only after the dialog is confirmed", async () => {
    expect.hasAssertions();

    const archive = `POST /styles/${REAL.id}/archive`;
    const seen = show("owner", { [archive]: json(200, { ...REAL, archived: true }) });
    fireEvent.click(await screen.findByRole("button", { name: m.styles_archive({ name: "Realismo" }) }));
    const dialog = await screen.findByRole("dialog", { name: m.styles_archive_title({ name: "Realismo" }) });

    expect(within(dialog).getByText(m.styles_archive_body())).toBeDefined();
    expect(sent(seen, "POST")).toStrictEqual([]);

    fireEvent.click(within(dialog).getByRole("button", { name: m.styles_archive_confirm() }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    expect(sent(seen, "POST")).toStrictEqual([{ key: archive, body: undefined }]);
  });

  it("archives nothing when the dialog is cancelled", async () => {
    expect.hasAssertions();

    const seen = show("owner");
    fireEvent.click(await screen.findByRole("button", { name: m.styles_archive({ name: "Realismo" }) }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: m.common_cancel() }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    expect(sent(seen, "POST")).toStrictEqual([]);
  });

  it("restores an archived style", async () => {
    expect.hasAssertions();

    const restore = `POST /styles/${TRIBAL.id}/restore`;
    const seen = show("owner", {
      [restore]: json(200, { ...TRIBAL, archived: false }),
      [LIST]: onceThen(
        json(200, { items: ALL }),
        json(200, { items: [FINE, BLACK, REAL, { ...TRIBAL, archived: false }] }),
      ),
    });
    fireEvent.click(await screen.findByRole("button", { name: m.styles_restore({ name: "Tribal" }) }));

    await waitFor(async () => {
      await expect(activeNames()).resolves.toStrictEqual(["Fine line", "Blackwork", "Realismo", "Tribal"]);
    });

    expect(sent(seen, "POST")).toStrictEqual([{ key: restore, body: undefined }]);
    expect(screen.queryByRole("list", { name: m.styles_archived_title() })).toBeNull();
  });

  it("says there is no room when 40 styles are already active", async () => {
    expect.assertions(1);

    show("owner", {
      [`POST /styles/${TRIBAL.id}/restore`]: json(422, { code: "too_many_styles", message: "full" }),
    });
    fireEvent.click(await screen.findByRole("button", { name: m.styles_restore({ name: "Tribal" }) }));

    await expect(screen.findByText(m.styles_error_too_many())).resolves.toBeDefined();
  });
});
