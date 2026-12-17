import type { components } from "@tp/api-client";

type PublicImage = components["schemas"]["PublicImage"];
type MediaSource = components["schemas"]["MediaSource"];

/** The hero runs edge to edge. */
const HERO_SIZES = "100vw";

/** The variants as a `srcset`: each URL with its real pixel width, never its box (ruling T2). */
function srcSet(image: PublicImage): string {
  return image.sources.map((source) => `${source.url} ${source.width}w`).join(", ");
}

/** The widest variant, for `src`. The API lists them smallest first. */
function largestSource(image: PublicImage): MediaSource | undefined {
  return image.sources.at(-1);
}

export { HERO_SIZES, largestSource, srcSet };
