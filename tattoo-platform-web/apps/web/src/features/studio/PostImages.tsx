import type { ReactElement } from "react";

import { Badge } from "@/ui/Badge.tsx";

import type { PublicImage, PublicStyle } from "./loadStudio.ts";
import { StudioImage } from "./StudioImage.tsx";

/** Names can be 40 characters long: on a phone they wrap inside their badge. */
const WRAPS = "max-w-full shrink whitespace-normal wrap-anywhere";

/** The post's column: the prose measure from `sm` up, the full phone width below it. */
const IMAGE_SIZES = "(min-width: 42rem) 42rem, 100vw";

/** A photo's Tipo, under the photo. */
function PhotoTag({ tag }: { tag: PublicStyle | undefined }): ReactElement | undefined {
  if (tag === undefined) {
    return undefined;
  }
  return (
    <div className="px-4 sm:px-0">
      <Badge className={WRAPS}>{tag.name}</Badge>
    </div>
  );
}

/** Every image of the post at the column's full width, in the artist's order and uncropped. */
function PostImages({ images }: { images: readonly PublicImage[] }): ReactElement {
  return (
    <div className="flex flex-col gap-2 sm:gap-4">
      {images.map((image, index) => (
        <div key={image.sources[0]?.url ?? index} className="flex flex-col gap-2">
          <StudioImage
            image={image}
            sizes={IMAGE_SIZES}
            // The first image is the page's largest paint; the rest wait until they are near.
            load={index === 0 ? "first" : "lazy"}
            className="h-auto w-full bg-card sm:rounded-sm"
          />
          <PhotoTag tag={image.tag} />
        </div>
      ))}
    </div>
  );
}

export { PostImages };
