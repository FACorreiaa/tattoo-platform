import { describe, expect, it } from "vite-plus/test";

import { THEMES } from "./themes.ts";

const THEME_FILES = Object.keys(import.meta.glob("../../../../packages/ui-tokens/themes/*.css"));

describe("themes", () => {
  it("lists every theme file, Studio Ink first", () => {
    const names = THEME_FILES.map((file) => file.replace(/^.*\/(?<name>[^/]+)\.css$/u, "$<name>"));

    expect(THEMES[0]).toBe("studio-ink");
    expect([...THEMES].toSorted()).toStrictEqual(names.toSorted());
  });
});
