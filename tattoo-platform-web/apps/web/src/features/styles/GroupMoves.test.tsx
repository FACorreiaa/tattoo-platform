import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { json, onceThen, pause } from "@/testing/stubApi.ts";

import {
  BLACK,
  CATALOGUE,
  FINE,
  HEALED,
  LOOSE,
  REAL,
  ROMAN,
  STYLE_GROUP,
  SUBJECT_GROUP,
  TRIBAL,
} from "./stylesFixtures.ts";
import { choose, LIST, section, sent, show, withStyles } from "./stylesHarness.tsx";
import type { Style } from "./stylesQueries.ts";

describe("the groups on the page", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it('shows "Sem grupo" only when a value has no group', async () => {
    expect.assertions(1);

    show("owner");
    await section(STYLE_GROUP.name);

    expect(screen.queryByRole("region", { name: m.styles_ungrouped() })).toBeNull();
  });

  it('lists the values without a group under "Sem grupo", with nowhere to add more', async () => {
    expect.assertions(3);

    show("owner", { [LIST]: json(200, { ...CATALOGUE, ungrouped: [LOOSE] }) });
    const loose = within(await section(m.styles_ungrouped()));

    expect(loose.getByText(LOOSE.name)).toBeDefined();
    expect(loose.getByRole("button", { name: m.styles_actions({ name: LOOSE.name }) })).toBeDefined();
    expect(loose.queryByLabelText(m.styles_add_label())).toBeNull();
  });

  it("moves a value only once the dialog is confirmed, and keeps focus with it", async () => {
    expect.hasAssertions();

    const before = withStyles([FINE]);
    const gone: Style[] = [];
    const arrived = [ROMAN, { ...FINE, groupId: SUBJECT_GROUP.id, position: 1 }];
    const after = {
      ...CATALOGUE,
      items: [{ ...STYLE_GROUP, values: gone }, { ...SUBJECT_GROUP, values: arrived }, ...CATALOGUE.items.slice(2)],
    };
    const seen = show("owner", {
      [LIST]: onceThen(json(200, before), json(200, after)),
      [`PATCH /styles/${FINE.id}`]: json(200, arrived[1]),
    });
    const { dialog } = await choose(FINE.name, m.styles_move_short());
    fireEvent.change(dialog.getByRole("combobox", { name: m.styles_move_to() }), {
      target: { value: SUBJECT_GROUP.id },
    });
    await pause(50);

    expect(sent(seen, "PATCH")).toStrictEqual([]);

    fireEvent.click(dialog.getByRole("button", { name: m.styles_move_short() }));

    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByRole("button", { name: m.styles_actions({ name: FINE.name }) }));
    });

    expect(sent(seen, "PATCH")).toStrictEqual([
      { key: `PATCH /styles/${FINE.id}`, body: { groupId: SUBJECT_GROUP.id } },
    ]);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("keeps the dialog, and focus in it, when the API refuses a move", async () => {
    expect.hasAssertions();

    show("owner", {
      [`PATCH /styles/${ROMAN.id}`]: json(409, { code: "photo_group_locked", message: "locked" }),
    });
    const { dialog } = await choose(ROMAN.name, m.styles_move_short());
    const confirm = dialog.getByRole("button", { name: m.styles_move_short() });
    confirm.focus();
    fireEvent.click(confirm);

    await expect(dialog.findByText(m.styles_error_photo_locked())).resolves.toBeDefined();
    expect(screen.getByRole("dialog").contains(document.activeElement)).toBe(true);
  });

  it("puts a restored value back in its group", async () => {
    expect.hasAssertions();

    const back = { ...TRIBAL, archived: false };
    const restored = withStyles([FINE, BLACK, REAL, back]);
    const seen = show("owner", {
      [`POST /styles/${TRIBAL.id}/restore`]: json(200, back),
      [LIST]: onceThen(json(200, CATALOGUE), json(200, restored)),
    });
    fireEvent.click(await screen.findByRole("button", { name: m.styles_restore({ name: TRIBAL.name }) }));

    await waitFor(async () => {
      expect(within(await section(STYLE_GROUP.name)).getByText(TRIBAL.name)).toBeDefined();
    });

    expect(sent(seen, "POST")).toHaveLength(1);
    expect(screen.queryByRole("list", { name: m.styles_archived_title() })).toBeNull();
  });

  it("lists an archived group apart, restores it, and offers no restore of its values", async () => {
    expect.hasAssertions();

    const archived = { ...SUBJECT_GROUP, archived: true, values: [{ ...ROMAN, archived: true }] };
    const restore = `POST /style-groups/${SUBJECT_GROUP.id}/restore`;
    const seen = show("owner", {
      [LIST]: json(200, { items: [{ ...STYLE_GROUP, values: [FINE] }, archived], ungrouped: [] }),
      [restore]: json(422, { code: "too_many_style_groups", message: "full" }),
    });
    const list = await screen.findByRole("list", { name: m.styles_archived_title() });

    expect(screen.queryByRole("region", { name: SUBJECT_GROUP.name })).toBeNull();
    expect(within(list).queryByText(ROMAN.name)).toBeNull();

    fireEvent.click(within(list).getByRole("button", { name: m.styles_group_restore({ name: SUBJECT_GROUP.name }) }));

    await expect(screen.findByText(m.styles_error_too_many_groups())).resolves.toBeDefined();
    expect(sent(seen, "POST")).toStrictEqual([{ key: restore, body: undefined }]);
  });

  it("adds a group by its trimmed name", async () => {
    expect.hasAssertions();

    const seen = show("owner", {
      "POST /style-groups": json(422, { code: "style_group_name_taken", message: "taken" }),
    });
    fireEvent.change(await screen.findByLabelText(m.styles_group_name_label()), { target: { value: " Estilo " } });
    fireEvent.click(screen.getByRole("button", { name: m.styles_group_add() }));

    await expect(screen.findByText(m.styles_error_group_taken())).resolves.toBeDefined();
    expect(sent(seen, "POST")).toStrictEqual([{ key: "POST /style-groups", body: { name: "Estilo" } }]);
  });

  it("shows an artist every group to read", async () => {
    expect.assertions(3);

    show("artist");
    const photo = within(await section("Tipo"));

    expect(photo.getByText(HEALED.name)).toBeDefined();
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(screen.queryAllByRole("button")).toStrictEqual([]);
  });
});
