import { act, cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { post } from "@/features/studio/galleryFixtures.ts";
import { m } from "@/paraglide/messages.js";
import { held, json, offline, onceThen } from "@/testing/stubApi.ts";

import { readDraft } from "./draftStorage.ts";
import { bodies, on, press, settle } from "./intakeHarness.ts";
import { loadStylePosts } from "./loadStylePosts.ts";
import { button, GROUPED, offering, open, pick, POSTS, STYLES, work, works } from "./styleHarness.ts";

const FINELINE = { id: "fineline", name: "Fineline" };

describe("the style step", () => {
  // The pictures' chunk, so that no test waits for it.
  beforeAll(async () => {
    await loadStylePosts();
  });

  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("is the first of five steps, with the studio's styles and nothing chosen", async () => {
    expect.assertions(5);

    const seen = await open();

    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Passo 1 de 5: O estilo");
    expect(screen.getAllByRole("radio").map((chip) => chip.textContent)).toStrictEqual(["Fineline", "Blackwork"]);
    expect(button(m.intake_style_confirm())).toBeNull();
    expect(button(m.intake_next())).toBeNull();
    expect(bodies(seen, POSTS)).toHaveLength(0);
  });

  it("is left out by a studio that offers no style: four steps, from the idea", async () => {
    expect.assertions(1);

    await open(offering([]));

    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Passo 1 de 4: A tua ideia");
  });

  it("shows the studio's work in the style picked, each to its page in a new tab, and records no view", async () => {
    expect.assertions(5);

    const seen = await open();
    await pick("Fineline");

    expect(works()).toStrictEqual(["/demo/p/fineline-a", "/demo/p/fineline-b"]);

    const link = screen.getByRole("link", { name: `Trabalho fineline-a ${m.intake_style_new_tab()}` });

    expect(link.getAttribute("target")).toBe("_blank");
    expect(link.getAttribute("rel")).toContain("noopener");

    const image = within(link).getByRole("img", { name: "Trabalho fineline-a" });

    expect([image.getAttribute("width"), image.getAttribute("height")]).toStrictEqual(["1200", "1800"]);
    expect(seen.filter(({ key }) => key.startsWith("POST"))).toHaveLength(0);
  });

  it("takes the style on «É isto que quero»", async () => {
    expect.assertions(2);

    await open();
    await pick("Fineline");

    expect(readDraft("demo").styleId).toBe("");

    press(m.intake_style_confirm());
    await on(m.intake_step_idea());

    expect(readDraft("demo").styleId).toBe("fineline");
  });

  it("goes on with no style on «Ainda não sei», even while one is picked", async () => {
    expect.assertions(1);

    await open();
    await pick("Fineline");
    press(m.intake_style_unsure());
    await on(m.intake_step_idea());

    expect(readDraft("demo")).toMatchObject({ styleId: "", stylePick: "" });
  });

  it("goes back to the styles on «Escolher outro», with the focus on them", async () => {
    expect.assertions(3);

    await open();
    await pick("Fineline");
    press(m.intake_style_other());
    await settle();

    expect(works()).toStrictEqual([]);
    expect(button(m.intake_style_confirm())).toBeNull();
    expect(document.activeElement?.closest("[role=radiogroup]")).not.toBeNull();
  });

  it("says that there is no work in the style yet, and goes on all the same", async () => {
    expect.assertions(3);

    await open(offering(STYLES, { [POSTS]: work() }));
    await pick("Blackwork");

    expect(screen.getByText(m.intake_style_empty())).toBeDefined();
    expect(works()).toStrictEqual([]);

    press(m.intake_style_confirm());
    await on(m.intake_step_idea());

    expect(readDraft("demo").styleId).toBe("blackwork");
  });

  it("leaves out a post whose images are not ready, and says so when none is", async () => {
    expect.assertions(1);

    const bare = json(200, { items: [post("bare", { images: [] })], applied: [FINELINE], sort: "recent" });
    await open(offering(STYLES, { [POSTS]: bare }));
    await pick("Fineline");

    expect(screen.getByText(m.intake_style_empty())).toBeDefined();
  });

  it("offers the portfolio in a new tab when the work cannot be shown, and goes on all the same", async () => {
    expect.assertions(4);

    await open(offering(STYLES, { [POSTS]: offline }));
    await pick("Fineline");
    const link = screen.getByRole("link", { name: `${m.intake_style_portfolio()} ${m.intake_style_new_tab()}` });

    expect(link.getAttribute("href")).toBe("/demo");
    expect(link.getAttribute("target")).toBe("_blank");
    expect(works()).toStrictEqual([]);

    press(m.intake_style_confirm());

    await expect(on(m.intake_step_idea())).resolves.toBeDefined();
  });

  it("does not wait for the work, nor show one style's under another", async () => {
    expect.assertions(3);

    const slow = held();
    const after = work("b");
    await open(offering(STYLES, { [POSTS]: onceThen(slow.handler, after) }));
    await pick("Fineline");

    expect(button(m.intake_style_confirm())).not.toBeNull();

    await pick("Blackwork");
    slow.release(Response.json({ items: [post("late")], applied: [FINELINE], sort: "recent" }));
    await settle();

    expect(works()).toStrictEqual(["/demo/p/blackwork-b"]);
    expect(screen.getByRole("heading", { level: 2, name: m.intake_style_work({ style: "Blackwork" }) })).toBeDefined();
  });

  it("shows each group's name when there is more than one, as a single choice", async () => {
    expect.assertions(4);

    await open(offering(GROUPED));
    const groups = screen.getAllByRole("group").map((group) => ({
      name: group.querySelector("legend")?.textContent,
      chips: within(group)
        .getAllByRole("radio")
        .map((chip) => chip.textContent),
    }));

    expect(groups).toStrictEqual([
      { name: "Estilo", chips: ["Fineline", "Blackwork"] },
      { name: "Assunto", chips: ["Animais"] },
      { name: m.studio_gallery_other_group(), chips: ["Sem grupo"] },
    ]);
    expect(screen.getAllByRole("radiogroup")).toHaveLength(1);

    await pick("Fineline");
    await pick("Animais");

    expect(screen.getAllByRole("radio", { checked: true }).map((chip) => chip.textContent)).toStrictEqual(["Animais"]);
    expect(works()).toStrictEqual(["/demo/p/animals-a", "/demo/p/animals-b"]);
  });

  it("crosses the groups with the arrow keys", async () => {
    expect.assertions(1);

    await open(offering(GROUPED));
    const chip = screen.getByRole("radio", { name: "Blackwork" });
    act(() => {
      chip.focus();
    });
    fireEvent.keyDown(chip, { key: "ArrowRight" });
    await settle();

    expect(document.activeElement?.textContent).toBe("Animais");
  });

  it("shows no group's name when there is one", async () => {
    expect.assertions(2);

    await open(offering(GROUPED.slice(0, 2)));

    expect(screen.queryAllByRole("group")).toHaveLength(0);
    expect(screen.queryByText("Estilo")).toBeNull();
  });
});
