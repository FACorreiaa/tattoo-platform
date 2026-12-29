import type { components } from "@tp/api-client";

type PublicImage = components["schemas"]["PublicImage"];
type MediaSource = components["schemas"]["MediaSource"];

/** The full viewport width, in `vw`: the hero's box is never narrower. */
const FULL_WIDTH_VW = 100;

/**
 * The hero's crops below `lg`, widest screens first, as in StudioHero's classes: `sm:aspect-video` and
 * `aspect-4/5`, at Tailwind's `sm` (40rem). Each box is `boxHeight / boxWidth` of the viewport's width tall.
 * Change them together.
 */
const HERO_CROPS = [
  { media: "(min-width: 40rem)", boxHeight: 9, boxWidth: 16 },
  { media: "", boxHeight: 5, boxWidth: 4 },
] as const;

/** From `lg` the photo is uncropped, beside the name, and at most 7/12 of the viewport wide (heroBox.ts). */
const HERO_SPLIT = "(min-width: 64rem) 59vw";

/**
 * The hero's `sizes` for this cover. Below `lg`, `object-cover` fills the box, so the image is drawn
 * max(viewport width, box height × the cover's width / height) wide: a landscape cover in the phone's 4:5
 * crop is about twice the screen's width, and asking for less would stretch a smaller variant over it.
 * The preloads use the same string, or the browser fetches the cover twice: loadStudio.ts, and the one the server
 * writes into the page (heroPicture in the API's internal/features/sharing). Change them together.
 */
function heroSizes(image: PublicImage): string {
  const slots = HERO_CROPS.map(({ media, boxHeight, boxWidth }) => ({
    media,
    vw: Math.max(FULL_WIDTH_VW, Math.ceil((FULL_WIDTH_VW * boxHeight * image.width) / (boxWidth * image.height))),
  }));
  // A condition that asks for what the next narrower one asks for adds nothing.
  const crops = slots
    .filter((slot, index) => slot.vw !== slots[index + 1]?.vw)
    .map(({ media, vw }) => (media === "" ? `${vw}vw` : `${media} ${vw}vw`));
  return [HERO_SPLIT, ...crops].join(", ");
}

/** The variants as a `srcset`: each URL with its real pixel width, never its box (ruling T2). */
function srcSet(image: PublicImage): string {
  return image.sources.map((source) => `${source.url} ${source.width}w`).join(", ");
}

/** The widest variant, for `src`. The API lists them smallest first. */
function largestSource(image: PublicImage): MediaSource | undefined {
  return image.sources.at(-1);
}

export { heroSizes, largestSource, srcSet };
