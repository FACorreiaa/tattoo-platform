import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { json, onceThen } from "@/testing/stubApi.ts";

import type { StyleGroupList } from "./groupsQueries.ts";
import { CATALOGUE, FINE, HEALED, LOOSE, PHOTO_GROUP, ROMAN, STYLE_GROUP, SUBJECT_GROUP } from "./stylesFixtures.ts";
import { choose, LIST, openMenu, section, sent, show } from "./stylesHarness.tsx";

function button(name: string): HTMLElement {
  return screen.getByRole("button", { name });
}

/** The group headings, top to bottom, "Arquivados" left out. */
function headings(): (string | null)[] {
  return screen
    .getAllByRole("heading", { level: 2 })
    .map((heading) => heading.textContent)
    .filter((text) => text !== m.styles_archived_title());
}

describe("a group of tags", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("gives the photo group its hint and a way to add values, but no arrows", async () => {
    expect.assertions(3);

    show("owner");
    const photo = within(await section(PHOTO_GROUP.name));

    expect(photo.getByText(m.styles_group_photo_hint())).toBeDefined();
    expect(photo.getByLabelText(m.styles_add_label())).toBeDefined();
    expect(photo.queryByRole("button", { name: m.styles_group_up({ name: "Tipo" }) })).toBeNull();
  });

  it.each([
    [
      "a post group's value",
      FINE.name,
      () => [m.styles_rename_short(), m.styles_move_short(), m.styles_archive_confirm()],
    ],
    ["a photo group's value", HEALED.name, () => [m.styles_rename_short(), m.styles_archive_confirm()]],
    [
      "a value without a group",
      LOOSE.name,
      () => [m.styles_rename_short(), m.styles_move_short(), m.styles_archive_confirm()],
    ],
    ["a post group", SUBJECT_GROUP.name, () => [m.styles_group_rename(), m.styles_group_archive()]],
    ["the photo group", PHOTO_GROUP.name, () => [m.styles_group_rename()]],
  ])("offers the actions of %s", async (_what, name, items) => {
    expect.assertions(1);

    show("owner", { [LIST]: json(200, { ...CATALOGUE, ungrouped: [LOOSE] }) });
    const { menu } = await openMenu(name);

    expect(menu.getAllByRole("menuitem").map((item) => item.textContent)).toStrictEqual(items());
  });

  it("returns focus to the actions button after Escape", async () => {
    expect.hasAssertions();

    show("owner");
    const { trigger } = await choose(ROMAN.name, m.styles_move_short());
    fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(document.activeElement).toBe(trigger);
    });
  });

  it("says what a name may be under each field that adds one", async () => {
    expect.assertions(1);

    show("owner");
    await section(PHOTO_GROUP.name);

    // Three groups' value fields, and the field for a new group.
    expect(screen.getAllByText(m.styles_name_hint())).toHaveLength(4);
  });

  it("offers no move when there is no other post group", async () => {
    expect.assertions(1);

    show("owner", { [LIST]: json(200, { items: [STYLE_GROUP, PHOTO_GROUP], ungrouped: [] }) });
    const { menu } = await openMenu(FINE.name);

    expect(menu.queryByRole("menuitem", { name: m.styles_move_short() })).toBeNull();
  });

  it('offers the other post groups in the "Mover" dialog, the first preselected', async () => {
    expect.assertions(3);

    show("owner");
    const { dialog } = await choose(ROMAN.name, m.styles_move_short());
    const select = dialog.getByRole<HTMLSelectElement>("combobox", { name: m.styles_move_to() });

    expect(screen.getByRole("dialog", { name: m.styles_move({ name: ROMAN.name }) })).toBeDefined();
    expect(Array.from(select.options, (option) => option.textContent)).toStrictEqual(["Estilo"]);
    expect(select.value).toBe(STYLE_GROUP.id);
  });

  it.each([
    ["rename a value", ROMAN.name, () => m.styles_rename_short()],
    ["move a value", ROMAN.name, () => m.styles_move_short()],
    ["archive a value", ROMAN.name, () => m.styles_archive_confirm()],
    ["rename a group", SUBJECT_GROUP.name, () => m.styles_group_rename()],
    ["archive a group", SUBJECT_GROUP.name, () => m.styles_group_archive()],
  ])("returns focus to the actions button after Cancel: %s", async (_what, name, item) => {
    expect.hasAssertions();

    show("owner");
    const { trigger, dialog } = await choose(name, item());
    fireEvent.click(dialog.getByRole("button", { name: m.common_cancel() }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(document.activeElement).toBe(trigger);
    });
  });

  it("cannot move the first group up", async () => {
    expect.assertions(2);

    show("owner");
    await section(STYLE_GROUP.name);

    expect(button(m.styles_group_up({ name: "Estilo" })).hasAttribute("disabled")).toBe(true);
    expect(button(m.styles_group_up({ name: "Assunto" })).hasAttribute("disabled")).toBe(false);
  });

  it("moves a post group up past the photo group", async () => {
    expect.hasAssertions();

    const below: StyleGroupList = {
      items: [STYLE_GROUP, { ...PHOTO_GROUP, position: 1 }, { ...SUBJECT_GROUP, position: 2 }],
      ungrouped: [],
    };
    const above: StyleGroupList = {
      items: [STYLE_GROUP, { ...SUBJECT_GROUP, position: 1 }, { ...PHOTO_GROUP, position: 2 }],
      ungrouped: [],
    };
    const seen = show("owner", {
      [LIST]: onceThen(json(200, below), json(200, above)),
      [`PATCH /style-groups/${SUBJECT_GROUP.id}`]: json(200, SUBJECT_GROUP),
      [`PATCH /style-groups/${PHOTO_GROUP.id}`]: json(200, PHOTO_GROUP),
    });
    await section(STYLE_GROUP.name);
    fireEvent.click(button(m.styles_group_up({ name: "Assunto" })));

    await waitFor(() => {
      expect(headings()).toStrictEqual(["Estilo", "Assunto", "Tipo"]);
    });
    await waitFor(() => {
      expect(sent(seen, "PATCH")).toHaveLength(2);
    });

    expect(sent(seen, "PATCH")).toStrictEqual(
      expect.arrayContaining([
        { key: `PATCH /style-groups/${SUBJECT_GROUP.id}`, body: { position: 1 } },
        { key: `PATCH /style-groups/${PHOTO_GROUP.id}`, body: { position: 2 } },
      ]),
    );
  });

  it("renames a group in a dialog", async () => {
    expect.hasAssertions();

    const seen = show("owner", { [`PATCH /style-groups/${PHOTO_GROUP.id}`]: json(200, PHOTO_GROUP) });
    const { dialog } = await choose(PHOTO_GROUP.name, m.styles_group_rename());

    expect(screen.getByRole("dialog", { name: m.styles_group_rename_named({ name: "Tipo" }) })).toBeDefined();

    fireEvent.change(dialog.getByLabelText(m.styles_group_name_label()), { target: { value: "Fotografia" } });
    fireEvent.click(dialog.getByRole("button", { name: m.styles_save() }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    expect(sent(seen, "PATCH")).toStrictEqual([
      { key: `PATCH /style-groups/${PHOTO_GROUP.id}`, body: { name: "Fotografia" } },
    ]);
  });

  it("archives a group only after the dialog is confirmed", async () => {
    expect.hasAssertions();

    const archive = `POST /style-groups/${SUBJECT_GROUP.id}/archive`;
    const seen = show("owner", { [archive]: json(200, { ...SUBJECT_GROUP, archived: true }) });
    const { dialog } = await choose(SUBJECT_GROUP.name, m.styles_group_archive());

    expect(screen.getByRole("dialog", { name: m.styles_group_archive_title({ name: "Assunto" }) })).toBeDefined();
    expect(dialog.getByText(m.styles_group_archive_body())).toBeDefined();
    expect(seen.filter(({ key }) => key === archive)).toHaveLength(0);

    fireEvent.click(dialog.getByRole("button", { name: m.styles_archive_confirm() }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    expect(seen.filter(({ key }) => key === archive)).toHaveLength(1);
  });
});
