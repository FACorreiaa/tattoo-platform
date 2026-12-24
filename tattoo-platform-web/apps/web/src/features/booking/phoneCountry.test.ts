import { screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { json } from "@/testing/stubApi.ts";

import { STUDIO_NAME } from "./bookingFixtures.ts";
import { bodies, chooseTime, INTAKE, openForm, press, saysField, setUp, tearDown, type } from "./bookingHarness.ts";

const LISBON = json(200, { studioName: STUDIO_NAME, phoneCountry: { prefix: "+351", national: "^[29][0-9]{8}$" } });

function fillWith(phone: string): void {
  chooseTime();
  type(m.intake_name_label(), "Marta Sol");
  type(m.intake_phone_label(), phone);
}

describe("the phone on the booking form", () => {
  beforeEach(setUp);

  afterEach(tearDown);

  it("needs no code for a number of the studio's country", async () => {
    expect.assertions(2);

    const seen = await openForm({ [INTAKE]: LISBON });

    expect(saysField(m.intake_phone_label())).toBe(m.intake_phone_hint_other({ prefix: "+351" }));

    fillWith("912 345 678");
    await press(m.book_submit());

    // As typed: the API gives it its code.
    expect(bodies(seen)).toMatchObject([{ phone: "912 345 678" }]);
  });

  it("needs the code for another country's", async () => {
    expect.assertions(2);

    const seen = await openForm({ [INTAKE]: LISBON });
    fillWith("612 345 678");
    await press(m.book_submit());

    expect(saysField(m.intake_phone_label())).toBe(m.intake_phone_error());
    expect(bodies(seen)).toStrictEqual([]);
  });

  it("needs the code for every number when the studio's country is not known", async () => {
    expect.assertions(3);

    const seen = await openForm();

    expect(saysField(m.intake_phone_label())).toBe(m.intake_phone_hint());

    fillWith("912 345 678");
    await press(m.book_submit());

    expect(screen.getByLabelText(m.intake_phone_label()).getAttribute("aria-invalid")).toBe("true");
    expect(bodies(seen)).toStrictEqual([]);
  });
});
