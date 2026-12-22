import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { json, onceThen } from "@/testing/stubApi.ts";

import type { StyleGroupList } from "./groupsQueries.ts";
import { PHOTO_GROUP, STYLE_GROUP, SUBJECT_GROUP } from "./stylesFixtures.ts";
import { LIST, section, sent, show } from "./stylesHarness.tsx";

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

  it("gives the photo group a rename, its hint and a way to add values", async () => {
    expect.assertions(3);

    show("owner");
    const photo = within(await section(PHOTO_GROUP.name));

    expect(photo.getByRole("button", { name: m.styles_group_rename() })).toBeDefined();
    expect(photo.getByText(m.styles_group_photo_hint())).toBeDefined();
    expect(photo.getByLabelText(m.styles_add_label())).toBeDefined();
  });

  it("gives the photo group no archive, arrows or move", async () => {
    expect.assertions(3);

    show("owner");
    const photo = within(await section(PHOTO_GROUP.name));

    expect(photo.queryByRole("button", { name: m.styles_group_archive() })).toBeNull();
    expect(photo.queryByRole("button", { name: m.styles_group_up({ name: "Tipo" }) })).toBeNull();
    expect(photo.queryByRole("combobox")).toBeNull();
  });

  it("offers to move a value to the other post groups only", async () => {
    expect.assertions(1);

    show("owner");
    const subject = within(await section(SUBJECT_GROUP.name));
    const move = subject.getByRole("combobox", { name: m.styles_move_to() });

    // The first, empty option is the resting one, so that any group can be picked.
    expect(
      within(move)
        .getAllByRole("option")
        .map((option) => option.textContent),
    ).toStrictEqual(["", "Estilo"]);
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
    fireEvent.click(within(await section(PHOTO_GROUP.name)).getByRole("button", { name: m.styles_group_rename() }));
    const dialog = within(await screen.findByRole("dialog", { name: m.styles_group_rename() }));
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
    fireEvent.click(within(await section(SUBJECT_GROUP.name)).getByRole("button", { name: m.styles_group_archive() }));
    const dialog = within(await screen.findByRole("dialog", { name: m.styles_group_archive() }));

    expect(dialog.getByText(m.styles_group_archive_body())).toBeDefined();
    expect(seen.filter(({ key }) => key === archive)).toHaveLength(0);

    fireEvent.click(dialog.getByRole("button", { name: m.styles_archive_confirm() }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    expect(seen.filter(({ key }) => key === archive)).toHaveLength(1);
  });
});
