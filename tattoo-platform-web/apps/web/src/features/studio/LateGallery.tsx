import type { ComponentProps, ReactElement } from "react";

import { LatePart } from "@/features/visitor/LatePart.tsx";
import { m } from "@/paraglide/messages.js";

import type { Gallery } from "./Gallery.tsx";

async function loadGallery(): Promise<typeof Gallery> {
  const module = await import("./Gallery.tsx");
  return module.Gallery;
}

/**
 * The studio's work, in its own chunk, fetched once the hero is on screen: the page's first load stays within its
 * budget (tools/check-bundle.ts), and the "Ver mais" button's code is not paid for up front.
 */
function LateGallery(props: ComponentProps<typeof Gallery>): ReactElement {
  return <LatePart load={loadGallery} props={props} missing={m.studio_gallery_missing()} />;
}

export { LateGallery };
