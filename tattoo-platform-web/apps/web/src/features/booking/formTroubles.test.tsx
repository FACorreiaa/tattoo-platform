import { screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { offline, onceThen } from "@/testing/stubApi.ts";

import {
  choose,
  focused,
  FORM_READ,
  FORM_SEND,
  press,
  refuse,
  saysField,
  saysGroup,
  setUp,
  tearDown,
  type,
  valueOf,
} from "./bookingHarness.ts";
import { accept, acceptBox, bare, form, ofAge, openForm, sent } from "./formHarness.ts";

describe("a form before a session that does not go through", () => {
  beforeEach(setUp);

  afterEach(tearDown);

  it("asks again when the policies changed meanwhile, and keeps the answers", async () => {
    expect.assertions(5);

    let version = 3;
    const seen = await openForm({
      [FORM_READ]: (request) => form({ policyVersion: version })(request),
      [FORM_SEND]: onceThen(refuse(422, "policy_outdated"), form({ state: "submitted" })),
    });
    ofAge();
    type(m.form_design_label(), "Traço fino");
    accept();
    version = 4;
    await press(m.form_submit());

    expect(focused()).toBe(m.form_error_outdated());
    expect(acceptBox()?.getAttribute("aria-checked")).toBe("false");
    expect(valueOf(m.form_design_label())).toBe("Traço fino");

    accept();

    expect(screen.queryByText(m.form_error_outdated())).toBeNull();

    await press(m.form_submit());

    expect(sent(seen)).toMatchObject([{ acknowledgedPolicyVersion: 3 }, { acknowledgedPolicyVersion: 4 }]);
  });

  it("says what is wrong with each answer, and sends none", async () => {
    expect.assertions(5);

    const seen = await openForm({ [FORM_READ]: bare() });
    ofAge();
    type(m.form_idea_label(), "ã".repeat(1001));
    type(m.form_budget_label(), "muito");
    type(m.form_width_label(), "0,5");
    type(m.form_design_label(), "a\tb");
    await press(m.form_submit());

    expect(saysField(m.form_idea_label())).toBe(m.form_text_error());
    expect(saysField(m.form_design_label())).toBe(m.form_text_error());
    expect(saysField(m.form_budget_label())).toBe(m.form_budget_error());
    expect(saysField(m.form_width_label())).toBe(m.form_width_error());
    expect(sent(seen)).toStrictEqual([]);
  });

  it("wants all of a place, or none of it", async () => {
    expect.assertions(4);

    const seen = await openForm({ [FORM_READ]: bare() });
    ofAge();
    choose(m.form_view_label(), m.intake_view_front());
    await press(m.form_submit());

    expect(saysField(m.form_zone_label())).toBe(m.form_place_error());
    expect(saysGroup(m.form_side_label())).toBe(m.form_place_error());
    expect(sent(seen)).toStrictEqual([]);

    // Pressed again, the angle is taken back.
    choose(m.form_view_label(), m.intake_view_front());
    await press(m.form_submit());

    expect(sent(seen)).toMatchObject([{ details: {} }]);
  });

  it("says a field the studio refused, on that field", async () => {
    expect.assertions(1);

    await openForm({ [FORM_READ]: bare(), [FORM_SEND]: refuse(422, "invalid_budget") });
    ofAge();
    await press(m.form_submit());

    expect(saysField(m.form_budget_label())).toBe(m.form_budget_error());
  });

  it("does not claim that a form without an answer failed, and can send it again", async () => {
    expect.assertions(2);

    await openForm({ [FORM_SEND]: onceThen(offline, form({ state: "submitted" })) });
    ofAge();
    accept();
    await press(m.form_submit());

    expect(focused()).toBe(m.form_error_unknown());

    await press(m.form_submit());

    expect(screen.getByText(m.form_sent())).toBeDefined();
  });

  it.each([
    [409, "form_closed", m.form_error_closed],
    [404, "appointment_not_found", m.form_error_closed],
    [429, "too_many_requests", m.manage_cancel_too_many],
  ] as const)("says why it was refused: %i %s", async (status, code, words) => {
    expect.assertions(1);

    await openForm({ [FORM_SEND]: refuse(status, code) });
    ofAge();
    accept();
    await press(m.form_submit());

    expect(focused()).toBe(words());
  });

  it("offers to read it again when it did not come", async () => {
    expect.assertions(2);

    await openForm({ [FORM_READ]: onceThen(offline, form()) });

    expect(screen.getByText(m.form_missing())).toBeDefined();

    await press(m.common_retry());

    expect(screen.getByRole("radiogroup", { name: m.form_adult_label() })).toBeDefined();
  });

  it("says that it was closed since the page was opened", async () => {
    expect.assertions(2);

    await openForm({ [FORM_READ]: form({ state: "closed", details: {} }) });

    expect(screen.getByText(m.form_error_closed())).toBeDefined();
    expect(screen.queryByRole("radiogroup")).toBeNull();
  });
});
