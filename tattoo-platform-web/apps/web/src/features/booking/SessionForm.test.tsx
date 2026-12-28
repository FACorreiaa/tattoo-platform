import { screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { POLICIES } from "./bookingFixtures.ts";
import {
  appointment,
  choose,
  focused,
  FORM_READ,
  MANAGE,
  openLink,
  press,
  setUp,
  speak,
  tearDown,
  type,
  valueOf,
} from "./bookingHarness.ts";
import { accept, acceptBox, bare, form, ofAge, openForm, sent } from "./formHarness.ts";

describe("the form before a session, on its private link", () => {
  beforeEach(setUp);

  afterEach(tearDown);

  it("is not there while the session takes none", async () => {
    expect.assertions(1);

    await openLink();

    expect(screen.queryByText(m.form_title())).toBeNull();
  });

  it("is read only once it is asked for, and asks for the age before anything else", async () => {
    expect.assertions(5);

    const seen = await openLink({ [MANAGE]: appointment({ status: "confirmed", form: "open" }), [FORM_READ]: form() });

    expect(screen.getByText(m.form_lead())).toBeDefined();
    expect(seen.some(({ key }) => key === FORM_READ)).toBe(false);

    await press(m.form_open());

    expect(focused()).toBe(m.form_title());
    expect(screen.getByRole("radiogroup", { name: m.form_adult_label() })).toBeDefined();
    expect(screen.queryByRole("button", { name: m.form_submit() })).toBeNull();
  });

  it("sends a minor to the studio, and sends nothing of theirs", async () => {
    expect.assertions(3);

    const seen = await openForm();
    choose(m.form_adult_label(), m.form_no());

    expect(screen.getByText(m.form_minor())).toBeDefined();
    expect(screen.queryByRole("button", { name: m.form_submit() })).toBeNull();
    expect(sent(seen)).toStrictEqual([]);
  });

  it("does not tell someone who sent one before that nothing was sent", async () => {
    expect.assertions(3);

    await openLink({
      [MANAGE]: appointment({ status: "confirmed", form: "submitted" }),
      [FORM_READ]: form({ state: "submitted", submittedAt: "2027-01-03T10:00:00Z" }),
    });
    await press(m.form_change());
    choose(m.form_adult_label(), m.form_no());

    expect(screen.getByText(m.form_minor_sent())).toBeDefined();
    expect(screen.queryByText(m.form_minor())).toBeNull();
    expect(screen.queryByRole("button", { name: m.form_submit() })).toBeNull();
  });

  it("reads out that the studio has it, with the title that takes the focus", async () => {
    expect.assertions(2);

    await openForm({ [FORM_READ]: bare() });
    ofAge();
    await press(m.form_submit());

    expect(focused()).toBe(m.form_title());
    expect(screen.getByText(m.form_sent()).id).toBe(document.activeElement?.getAttribute("aria-describedby"));
  });

  it("starts with what the request said", async () => {
    expect.assertions(4);

    await openForm();
    ofAge();

    expect(valueOf(m.form_idea_label())).toBe("Um feto no braço");
    expect(valueOf(m.form_budget_label())).toBe("250,50");
    expect(valueOf(m.form_width_label())).toBe("12,5");
    expect(screen.getByLabelText(m.form_zone_label())).toHaveProperty("value", "forearm");
  });

  it("sends what it says in the end, and then says that the studio has it", async () => {
    expect.assertions(4);

    const seen = await openForm();
    ofAge();

    type(m.form_budget_label(), "300");
    type(m.form_design_label(), " Traço fino ");
    accept();
    await press(m.form_submit());

    expect(sent(seen)).toStrictEqual([
      {
        adult: true,
        acknowledgedPolicyVersion: 3,
        details: {
          idea: "Um feto no braço",
          budgetCents: 30_000,
          widthCm: 12.5,
          placement: { view: "front", zone: "forearm", side: "left" },
          designNotes: "Traço fino",
        },
      },
    ]);
    expect(screen.getByText(m.form_sent())).toBeDefined();
    expect(focused()).toBe(m.form_title());
    expect(screen.getByRole("button", { name: m.form_change() })).toBeDefined();
  });

  it("needs only the age when the studio has no policies", async () => {
    expect.assertions(2);

    const seen = await openForm({ [FORM_READ]: bare() });
    ofAge();

    expect(acceptBox()).toBeNull();

    await press(m.form_submit());

    expect(sent(seen)).toStrictEqual([{ adult: true, acknowledgedPolicyVersion: 0, details: {} }]);
  });

  it("shows the policies, the care before and after too, and waits for a yes", async () => {
    expect.assertions(5);

    const seen = await openForm();
    ofAge();

    expect(screen.getByText(POLICIES.preCare)).toBeDefined();
    expect(screen.getByText(POLICIES.aftercare)).toBeDefined();

    await press(m.form_submit());

    expect(sent(seen)).toStrictEqual([]);
    expect(screen.getByText(m.form_policies_error())).toBeDefined();
    expect(document.activeElement).toBe(acceptBox());
  });

  it("opens one that was sent with what it said", async () => {
    expect.assertions(3);

    await openLink({
      [MANAGE]: appointment({ status: "confirmed", form: "submitted" }),
      [FORM_READ]: form({ state: "submitted", submittedAt: "2027-01-03T10:00:00Z" }),
    });

    expect(screen.getByText(m.form_sent())).toBeDefined();

    await press(m.form_change());

    expect(valueOf(m.form_idea_label())).toBe("Um feto no braço");
    // They said so before; the policies are to be accepted as they are now.
    expect(acceptBox()?.getAttribute("aria-checked")).toBe("false");
  });

  it("keeps what was typed when the language changes", async () => {
    expect.assertions(2);

    await openForm();
    ofAge();
    type(m.form_design_label(), "Traço fino");
    await speak("en");

    expect(valueOf(m.form_design_label())).toBe("Traço fino");
    expect(document.body.textContent).toContain(m.form_title());
  });
});
