import type { ComponentProps, ReactElement } from "react";

import { useChunk } from "@/lib/useChunk.ts";

import type { Offer } from "./Offer.tsx";

async function loadOffer(): Promise<typeof Offer> {
  const module = await import("./Offer.tsx");
  return module.Offer;
}

/**
 * What the studio sells and its policies, in their own chunk: below the work, so fetched after it. If it does not
 * load, the page is without them.
 */
function LateOffer({ slug, onServices }: ComponentProps<typeof Offer>): ReactElement | undefined {
  const { Part } = useChunk(loadOffer);
  return Part === undefined ? undefined : <Part slug={slug} onServices={onServices} />;
}

export { LateOffer };
