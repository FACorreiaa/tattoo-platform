import type { ReactElement } from "react";

import type { Page } from "@/features/visitor/beacon.ts";
import { PublicFooter } from "@/features/visitor/PublicFooter.tsx";
import { useChunk } from "@/lib/useChunk.ts";

import type { PublicStudio } from "./loadStudio.ts";
import type { StudioContact } from "./StudioContact.tsx";

async function loadContact(): Promise<typeof StudioContact> {
  const module = await import("./StudioContact.tsx");
  return module.StudioContact;
}

/**
 * The footer of the pages that show the studio: who it is and how to reach it, over what every public page has. In a
 * chunk of its own, as it is at the foot of the page; if it does not load, the footer is without it.
 */
function StudioFooter({
  studio,
  counted,
  hasFootBar = false,
}: {
  studio: PublicStudio;
  /** The page it is on, where its openings are counted. */
  counted?: Page | undefined;
  /** Whether the page has "Pedir orçamento" at a phone's foot already. */
  hasFootBar?: boolean;
}): ReactElement {
  const { Part } = useChunk(loadContact);
  return (
    <PublicFooter slug={studio.slug} studio={studio.name} counted={counted}>
      {Part !== undefined && <Part studio={studio} hasFootBar={hasFootBar} />}
    </PublicFooter>
  );
}

export { StudioFooter };
