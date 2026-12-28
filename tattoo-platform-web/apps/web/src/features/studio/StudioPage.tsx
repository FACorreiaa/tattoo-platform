import type { ReactElement } from "react";
import { useRef, useState } from "react";

import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { MAIN_ID } from "@/ui/mainId.ts";

import { GuestSpots } from "./GuestSpots.tsx";
import type { PublicPostList, PublicStudio } from "./loadStudio.ts";
import { StudioFooter } from "./StudioFooter.tsx";
import { StudioHeader } from "./StudioHeader.tsx";
import { StudioHero } from "./StudioHero.tsx";
import { StudioParts } from "./StudioParts.tsx";

/** Until the offer is here, and without one. */
const NOBODY: readonly string[] = [];

/** `/{slug}`: the studio's public page. Phone first; visitors arrive from an Instagram bio link. */
function StudioPage({
  studio,
  posts,
  failure,
}: {
  studio: PublicStudio;
  posts: PublicPostList | undefined;
  failure: number | undefined;
}): ReactElement {
  useDocumentTitle(studio.name);
  const heroAsk = useRef<HTMLDivElement>(null);
  const [bookable, setBookable] = useState<readonly string[]>();
  // A filter that matches nothing, or failed, still has a gallery: it is the way out.
  const hasWork = posts === undefined || posts.items.length > 0 || posts.applied.length > 0;
  return (
    // On a phone, room below for the hero's fixed "Pedir orçamento".
    <div className="flex min-h-dvh flex-col bg-background text-foreground max-sm:pb-20">
      <StudioHeader
        slug={studio.slug}
        name={studio.name}
        hasWork={hasWork}
        hasServices={bookable !== undefined}
        heroAsk={heroAsk}
      />
      <main id={MAIN_ID} tabIndex={-1} className="flex-1">
        <section aria-labelledby="studio-name">
          <StudioHero slug={studio.slug} name={studio.name} profile={studio.profile} ask={heroAsk} />
          <GuestSpots slug={studio.slug} spots={studio.guestSpots} bookable={bookable ?? NOBODY} />
        </section>
        <StudioParts studio={studio} posts={posts} failure={failure} hasWork={hasWork} onServices={setBookable} />
      </main>
      <StudioFooter studio={studio} counted="studio_page" hasFootBar />
    </div>
  );
}

export { StudioPage };
