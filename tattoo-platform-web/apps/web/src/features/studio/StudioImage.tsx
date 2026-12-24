import type { CSSProperties, ReactElement } from "react";

import type { PublicImage } from "./loadStudio.ts";
import { largestSource, srcSet } from "./publicImage.ts";

/** `first`: the page's largest paint, fetched before anything else. `lazy`: fetched when it nears the viewport. */
type Load = "first" | "eager" | "lazy";

interface StudioImageProps {
  image: PublicImage;
  /** The slot it fills, for the browser to pick a variant (`sizes`). */
  sizes: string;
  load: Load;
  className: string;
  /** CSS variables for `className` to read. */
  style?: CSSProperties | undefined;
}

/**
 * A public image (DESIGN.md section 9): every variant at its real width, the upright original's size so
 * the page does not shift while it loads, and the artist's alt text (the API falls back to the title).
 */
function StudioImage({ image, sizes, load, className, style }: StudioImageProps): ReactElement {
  return (
    <img
      src={largestSource(image)?.url}
      srcSet={srcSet(image)}
      sizes={sizes}
      width={image.width}
      height={image.height}
      alt={image.alt}
      fetchPriority={load === "first" ? "high" : undefined}
      loading={load === "lazy" ? "lazy" : undefined}
      decoding="async"
      className={className}
      style={style}
    />
  );
}

export { StudioImage };
