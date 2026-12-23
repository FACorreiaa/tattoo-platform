import { describe, expect, it } from "vite-plus/test";

import { isEmail, isInstagram, isPhone } from "./contact.ts";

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
