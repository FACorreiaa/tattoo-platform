import { describe, expect, it } from "vite-plus/test";

import { dialled, isEmail, isInstagram, isPhone } from "./contact.ts";

// The cases of the API's own normalisers (internal/platform/contact): what passes here passes there.
describe(isPhone, () => {
  it.each(["+351 912 345 678", "(+44) 7700-900123", "00351912345678", "+351.912.345.678", " +34 600 000 117 "])(
    "takes %j",
    (text) => {
      expect(isPhone(text)).toBe(true);
    },
  );

  it.each(["912345678", "+123456", "+1234567890123456", "+0123", "+0351912345678", "", "+351 912 abc 678", "++351912"])(
    "refuses %j",
    (text) => {
      expect(isPhone(text)).toBe(false);
    },
  );
});

describe("a number of the studio's country", () => {
  const PORTUGAL = { prefix: "+351", national: "^[29][0-9]{8}$" };

  it.each([
    ["912 345 678", "+351 912 345 678"],
    [" 21.234-56 78 ", "+351 21.234-56 78"],
    ["+44 7700 900398", "+44 7700 900398"],
  ])("takes %j and shows %j", (typed, shown) => {
    expect(isPhone(typed, PORTUGAL)).toBe(true);
    expect(dialled(typed, PORTUGAL)).toBe(shown);
  });

  // Another country's without its code, and Portugal's without the "+": never guessed.
  it.each(["612 345 678", "351912345678", "91234567", "9123456789", ""])("refuses %j", (typed) => {
    expect(isPhone(typed, PORTUGAL)).toBe(false);
    expect(dialled(typed, PORTUGAL)).toBe(typed);
  });

  it("needs its code when the studio's country is not known", () => {
    expect(isPhone("912 345 678")).toBe(false);
    expect(dialled("912 345 678", undefined)).toBe("912 345 678");
  });
});

describe(isInstagram, () => {
  it.each(["@Ana.Tattoo", "ana_tattoo", "  @ana.tattoo  ", "a".repeat(30)])("takes %j", (text) => {
    expect(isInstagram(text)).toBe(true);
  });

  it.each(["a".repeat(31), "@@ana", "", "@", "ana tattoo", "ana-tattoo", "anã", "instagram.com/ana"])(
    "refuses %j",
    (text) => {
      expect(isInstagram(text)).toBe(false);
    },
  );
});

describe(isEmail, () => {
  it.each([" Ana@Example.COM ", "ana.maria+tattoo@mail.example.pt", `${"a".repeat(242)}@example.com`])(
    "takes %j",
    (text) => {
      expect(isEmail(text)).toBe(true);
    },
  );

  it.each([
    `${"a".repeat(243)}@example.com`,
    "",
    "ana",
    "@example.com",
    "ana@",
    "a@b",
    "a b@c.com",
    "ana@exa mple.com",
    "ana@b@example.com",
    "ana@.example.com",
    "ana@example.com.",
  ])("refuses %j", (text) => {
    expect(isEmail(text)).toBe(false);
  });
});
