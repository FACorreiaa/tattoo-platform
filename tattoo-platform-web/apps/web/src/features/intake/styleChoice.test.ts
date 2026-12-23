import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { json, onceThen } from "@/testing/stubApi.ts";

import { readDraft } from "./draftStorage.ts";
import {
  bodies,
  INTAKE,
  keepDraft,
  on,
  press,
  refuse,
  rules,
  settle,
  STUDIO_NAME,
  SUBMIT,
  visit,
} from "./intakeHarness.ts";
import { loadStylePosts } from "./loadStylePosts.ts";
import { button, offering, open, pick, STYLES, works } from "./styleHarness.ts";

describe("the style chosen", () => {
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

  it("still has the style and its work when the visitor comes back in the same tab", async () => {
    expect.assertions(3);

    await open();
    await pick("Fineline");
    cleanup();
    await open();

    expect(screen.getByRole("radio", { name: "Fineline", checked: true })).toBeDefined();
    expect(works()).toHaveLength(2);
    expect(button(m.intake_style_confirm())).not.toBeNull();
  });

  it("opens an earlier visit's draft where the visitor was, without a style the studio dropped", async () => {
    expect.assertions(2);

    keepDraft({ styleId: "gone", stylePick: "gone" });
    await open(offering(STYLES), "#size");

    await expect(on(m.intake_step_size())).resolves.toBeDefined();

    cleanup();
    await open(offering(STYLES), "#summary");

    expect(screen.getAllByText(m.intake_style_unsure())).toHaveLength(1);
  });

  it("is on the summary, with its way back, and in what was sent", async () => {
    expect.assertions(5);

    keepDraft({ styleId: "fineline", stylePick: "blackwork" });
    const seen = await open(offering(STYLES), "#summary");

    expect(screen.getByRole("region", { name: m.intake_step_style() }).textContent).toContain("Fineline");

    press(m.intake_edit_step({ step: m.intake_step_style() }));
    await on(m.intake_step_style());

    expect(screen.getByRole("radio", { checked: true }).textContent).toBe("Fineline");

    await pick("Blackwork");
    press(m.intake_style_confirm());
    await on(m.intake_step_summary());

    expect(screen.getByRole("region", { name: m.intake_step_style() }).textContent).toContain("Blackwork");

    press(m.intake_submit());
    await on(m.intake_sent_title());

    expect(bodies(seen, SUBMIT)).toMatchObject([{ styleId: "blackwork" }]);
    expect(screen.getByText("Blackwork")).toBeDefined();
  });

  it("comes back here from a style the studio stopped doing meanwhile", async () => {
    expect.assertions(4);

    let styles = STYLES;
    keepDraft({ styleId: "fineline", stylePick: "fineline" });
    visit(
      {
        ...offering(STYLES),
        [INTAKE]: (request) => rules({ styles })(request),
        [SUBMIT]: refuse(422, "declined_style"),
      },
      "#summary",
    );
    await on(m.intake_step_summary());
    styles = STYLES.slice(1);
    press(m.intake_submit());
    await on(m.intake_declined_title({ studio: STUDIO_NAME }));

    expect(screen.getByText(m.intake_declined_style())).toBeDefined();

    press(m.intake_declined_change());
    await on(m.intake_step_style());

    expect(screen.getAllByRole("radio").map((chip) => chip.textContent)).toStrictEqual(["Blackwork"]);
    expect(screen.queryByRole("radio", { checked: true })).toBeNull();

    press(m.intake_style_unsure());
    await settle();

    expect(readDraft("demo").styleId).toBe("");
  });

  it("says on the chips that a style is gone, and asks for the studio's styles again", async () => {
    expect.assertions(3);

    let styles = STYLES;
    keepDraft({ styleId: "fineline", stylePick: "fineline" });
    visit(
      {
        ...offering(STYLES),
        [INTAKE]: (request) => rules({ styles })(request),
        [SUBMIT]: refuse(422, "invalid_style"),
      },
      "#summary",
    );
    await on(m.intake_step_summary());
    styles = STYLES.slice(1);
    press(m.intake_submit());
    await on(m.intake_step_style());
    await settle();

    expect(screen.getByText(m.intake_style_gone())).toBeDefined();
    expect(screen.getAllByRole("radio").map((chip) => chip.textContent)).toStrictEqual(["Blackwork"]);

    await pick("Blackwork");

    expect(screen.queryByText(m.intake_style_gone())).toBeNull();
  });

  it.each([
    ["the studio's only style", STYLES.slice(0, 1)],
    ["every style", STYLES],
  ])("says on the summary that %s is gone, and sends the request without it", async (_name, before) => {
    expect.assertions(4);

    let styles = before;
    keepDraft({ styleId: "fineline", stylePick: "fineline" });
    const seen = visit(
      {
        ...offering(before),
        [INTAKE]: (request) => rules({ styles })(request),
        [SUBMIT]: onceThen(refuse(422, "invalid_style"), json(201, { replyDays: 2 })),
      },
      "#summary",
    );
    await on(m.intake_step_summary());
    styles = [];
    press(m.intake_submit());
    await settle();

    await expect(on(m.intake_step_summary())).resolves.toBeDefined();
    expect(document.activeElement?.textContent).toBe(m.intake_style_gone_send());

    press(m.intake_submit());
    await on(m.intake_sent_title());

    expect(bodies(seen, SUBMIT)[0]).toHaveProperty("styleId", "fineline");
    expect(bodies(seen, SUBMIT)[1]).not.toHaveProperty("styleId");
  });
});
