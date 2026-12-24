import type { PublicImage } from "./loadStudio.ts";

/**
 * The uncropped photo's box from `lg`, as the variables StudioHero's classes read: the largest of the cover's
 * own shape within 7/12 of the viewport's width and 85% of its height. Known before the image loads, so
 * nothing moves when it does.
 */
function heroBox({ width, height }: PublicImage): Record<`--hero-${string}`, string> {
  return {
    "--hero-ratio": `${width} / ${height}`,
    "--hero-width": `min(58.3333vw, ${width / height} * 85dvh)`,
  };
}

export { heroBox };
