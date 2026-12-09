/* oxlint-disable unicorn/no-null -- `stored` is `string | null`, as localStorage returns it. */
import { describe, expect, it } from "vite-plus/test";

import { resolveInitialLocale } from "./locale.ts";

// The same rules as the API's `i18n.Negotiate`: the primary language subtag decides, any case.
describe(resolveInitialLocale, () => {
  it.each([
    [null, ["pt-BR"], "pt-PT"],
    [null, ["es-AR", "en"], "es"],
    [null, ["de"], "pt-PT"],
    ["en", ["es"], "en"],
    ["xx", ["es"], "es"],
    ["pt", [], "pt-PT"],
    [null, [], "pt-PT"],
  ] as const)("(%j, %j) is %s", (stored, languages, expected) => {
    expect(resolveInitialLocale(stored, languages)).toBe(expected);
  });

  it("skips unsupported languages and takes the first supported one", () => {
    expect(resolveInitialLocale(null, ["de-DE", "fr", "en-GB", "es"])).toBe("en");
  });

  it("matches any case and either separator", () => {
    expect(resolveInitialLocale("EN_gb", [])).toBe("en");
    expect(resolveInitialLocale(null, ["PT-br"])).toBe("pt-PT");
    expect(resolveInitialLocale(" es ", ["en"])).toBe("es");
  });

  it("does not match a language that merely starts with a supported code", () => {
    expect(resolveInitialLocale("english", ["esperanto"])).toBe("pt-PT");
  });

  it("ignores an empty stored value", () => {
    expect(resolveInitialLocale("", ["en"])).toBe("en");
  });
});
