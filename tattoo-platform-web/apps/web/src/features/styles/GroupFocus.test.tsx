import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { held, json, onceThen, pause } from "@/testing/stubApi.ts";

import type { StyleGroupList } from "./groupsQueries.ts";
import { BLACK, CATALOGUE, FINE, PHOTO_GROUP, REAL, STYLE_GROUP, SUBJECT_GROUP, TRIBAL } from "./stylesFixtures.ts";
import { choose, LIST, section, sent, show, withStyles } from "./stylesHarness.tsx";

const GONE = { code: "style_not_found", message: "gone" };

function heading(level: 1 | 2, name: string): HTMLElement {
  return screen.getByRole("heading", { level, name });
}

/** Presses a button as a keyboard does: it has focus first. */
function press(button: HTMLElement): void {
  button.focus();
  fireEvent.click(button);
}

/** Picks "Arquivar" in the menu of `name` and confirms. */
async function archive(name: string, item: string): Promise<void> {
  const { dialog } = await choose(name, item);
  press(dialog.getByRole("button", { name: m.styles_archive_confirm() }));
}

/** The catalogue with "Assunto" archived or not. */
function withSubject(archived: boolean): StyleGroupList {
  return { items: [STYLE_GROUP, { ...SUBJECT_GROUP, archived }, PHOTO_GROUP], ungrouped: [] };
}

describe("focus after a change to the tags", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("goes to the section's heading after a value is archived", async () => {
    expect.hasAssertions();

    const after = withStyles([FINE, BLACK, { ...REAL, archived: true }]);
    show("owner", {
      [LIST]: onceThen(json(200, CATALOGUE), json(200, after)),
      [`POST /styles/${REAL.id}/archive`]: json(200, { ...REAL, archived: true }),
    });
    await archive(REAL.name, m.styles_archive_confirm());

    await waitFor(() => {
      expect(document.activeElement).toBe(heading(2, STYLE_GROUP.name));
    });
  });

  it("goes to the page's heading after a group is archived", async () => {
    expect.hasAssertions();

    const after = withSubject(true);
    show("owner", {
      [LIST]: onceThen(json(200, CATALOGUE), json(200, after)),
      [`POST /style-groups/${SUBJECT_GROUP.id}/archive`]: json(200, { ...SUBJECT_GROUP, archived: true }),
    });
    await archive(SUBJECT_GROUP.name, m.styles_group_archive());

    await waitFor(() => {
      expect(document.activeElement).toBe(heading(1, m.styles_title()));
    });
  });

  it("goes to a restored value, back in its group", async () => {
    expect.hasAssertions();

    const after = withStyles([FINE, BLACK, REAL, { ...TRIBAL, archived: false }]);
    show("owner", {
      [LIST]: onceThen(json(200, CATALOGUE), json(200, after)),
      [`POST /styles/${TRIBAL.id}/restore`]: json(200, { ...TRIBAL, archived: false }),
    });
    press(await screen.findByRole("button", { name: m.styles_restore({ name: TRIBAL.name }) }));

    await waitFor(() => {
      expect(document.activeElement).toBe(
        screen.getByRole("button", { name: m.styles_actions({ name: TRIBAL.name }) }),
      );
    });
  });

  it("goes to a restored group's heading", async () => {
    expect.hasAssertions();

    const before = withSubject(true);
    const after = withSubject(false);
    show("owner", {
      [LIST]: onceThen(json(200, before), json(200, after)),
      [`POST /style-groups/${SUBJECT_GROUP.id}/restore`]: json(200, SUBJECT_GROUP),
    });
    press(await screen.findByRole("button", { name: m.styles_group_restore({ name: SUBJECT_GROUP.name }) }));

    await waitFor(() => {
      expect(document.activeElement).toBe(heading(2, SUBJECT_GROUP.name));
    });
  });
});

describe("a move up or down that fails", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("reads the values again only once every position has been answered", async () => {
    expect.hasAssertions();

    const slow = held();
    const seen = show("owner", {
      [`PATCH /styles/${FINE.id}`]: json(404, GONE),
      [`PATCH /styles/${BLACK.id}`]: slow.handler,
    });
    press(await screen.findByRole("button", { name: m.styles_move_down({ name: FINE.name }) }));
    await pause(100);

    expect(sent(seen, "GET")).toHaveLength(1);

    slow.release(Response.json(BLACK));

    await waitFor(() => {
      expect(sent(seen, "GET")).toHaveLength(2);
    });
  });

  it("reads the groups again only once every position has been answered", async () => {
    expect.hasAssertions();

    const slow = held();
    const seen = show("owner", {
      [`PATCH /style-groups/${STYLE_GROUP.id}`]: json(404, GONE),
      [`PATCH /style-groups/${SUBJECT_GROUP.id}`]: slow.handler,
    });
    press(await screen.findByRole("button", { name: m.styles_group_down({ name: STYLE_GROUP.name }) }));
    await pause(100);

    expect(sent(seen, "GET")).toHaveLength(1);

    slow.release(Response.json(SUBJECT_GROUP));

    await waitFor(() => {
      expect(sent(seen, "GET")).toHaveLength(2);
    });
  });

  it("says why in the section of the group that was moved", async () => {
    expect.hasAssertions();

    show("owner", {
      [`PATCH /style-groups/${STYLE_GROUP.id}`]: json(404, { code: "style_group_not_found", message: "gone" }),
      [`PATCH /style-groups/${SUBJECT_GROUP.id}`]: json(200, SUBJECT_GROUP),
    });
    press(await screen.findByRole("button", { name: m.styles_group_down({ name: STYLE_GROUP.name }) }));
    const own = within(await section(STYLE_GROUP.name));

    await expect(own.findByRole("alert")).resolves.toBeDefined();
    expect(screen.getAllByRole("alert")).toHaveLength(1);
  });
});
