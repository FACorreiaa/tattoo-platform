import { describe, expect, it } from "vite-plus/test";

import type { PublicImage } from "./loadStudio.ts";
import { heroSizes } from "./publicImage.ts";

function cover(width: number, height: number): PublicImage {
  return { width, height, alt: "Capa", sources: [] };
}

/** The slot's width at a phone's viewport, from the last (default) entry of `sizes`, such as `188vw`. */
function phoneSlotPx(sizes: string, viewportPx: number): number {
  const fallback = sizes.split(",").at(-1)?.trim() ?? "";
  return (Number(fallback.replace(/vw$/u, "")) * viewportPx) / 100;
}

describe(heroSizes, () => {
  it("asks a phone for a landscape cover as wide as the 4:5 crop draws it, not the viewport", () => {
    // 390 px wide, 487.5 px tall; a 3:2 cover filling that height is 487.5 × 1600 / 1067 ≈ 731 px wide.
    const sizes = heroSizes(cover(1600, 1067));

    expect(sizes).toBe("(min-width: 40rem) 100vw, 188vw");
    expect(phoneSlotPx(sizes, 390)).toBeGreaterThanOrEqual(731);
  });

  it("keeps the viewport's width for a portrait cover, which the crop never widens", () => {
    expect(heroSizes(cover(1000, 1500))).toBe("100vw");
  });

  it("widens every crop that a very wide cover overflows", () => {
    // 3:1 against 4:5, 16:9 and 21:9: 375, 168.75 and 128.6 times the viewport, rounded up.
    expect(heroSizes(cover(3000, 1000))).toBe("(min-width: 64rem) 129vw, (min-width: 40rem) 169vw, 375vw");
  });

  it("is exact where the crop and the cover agree, with no rounding up past it", () => {
    // 8:5 at 4:5 is exactly twice the width.
    expect(heroSizes(cover(1600, 1000))).toBe("(min-width: 40rem) 100vw, 200vw");
  });
});
