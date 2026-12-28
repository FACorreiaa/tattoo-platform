import type { ReactElement } from "react";

import { LateOffer } from "@/features/booking/LateOffer.tsx";

import { LateGallery } from "./LateGallery.tsx";
import { LateHowItWorks } from "./LateHowItWorks.tsx";
import type { PublicPostList, PublicStudio } from "./loadStudio.ts";
import { SERVICES_ID, WORK_ID } from "./partIds.ts";

/** What comes below the hero, each in a chunk of its own: the work, or how it works, then the services and policies. */
function StudioParts({
  studio: { slug, profile },
  posts,
  failure,
  hasWork,
  onServices,
}: {
  studio: PublicStudio;
  posts: PublicPostList | undefined;
  failure: number | undefined;
  hasWork: boolean;
  /** Told the artists to ask a time of, once there are services to show. */
  onServices: (bookable: readonly string[] | undefined) => void;
}): ReactElement {
  return (
    <>
      {hasWork && (
        <div id={WORK_ID} tabIndex={-1} className="mx-auto w-full max-w-page px-4 pt-16 sm:px-6">
          <LateGallery slug={slug} initial={posts} failure={failure} />
        </div>
      )}
      {/* No cover means no published photo either: the API would have led with one. */}
      {profile.cover === undefined && <LateHowItWorks />}
      <div id={SERVICES_ID} tabIndex={-1}>
        <LateOffer slug={slug} onServices={onServices} />
      </div>
    </>
  );
}

export { StudioParts };
