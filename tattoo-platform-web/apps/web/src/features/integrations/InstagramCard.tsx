import type { ReactElement } from "react";

import { DisconnectInstagram } from "./DisconnectInstagram.tsx";
import { InstagramHeading } from "./InstagramHeading.tsx";
import { INSTAGRAM_ID } from "./instagramQueries.ts";
import { InstagramState } from "./InstagramState.tsx";
import { ReadFailed } from "./ReadFailed.tsx";
import { useGoToCard } from "./useCalendarNews.ts";
import { useInstagram } from "./useInstagram.ts";
import { useInstagramNews } from "./useInstagramNews.ts";

/**
 * The studio's Instagram, on the owner's studio page. Nothing until it is known that the studio can have one; a read
 * that fails before that is said only to an owner who came for the card.
 */
function InstagramCard({ studioSlug }: { studioSlug: string }): ReactElement | undefined {
  const { data, lastError, why, hasFailed, refetch } = useInstagram(studioSlug);
  const { news, isAwaited, onDisconnected } = useInstagramNews();
  const isShown = data === undefined ? isAwaited && hasFailed : data.status !== "off";
  useGoToCard(isShown && isAwaited ? (news ?? "link") : undefined, INSTAGRAM_ID);
  if (!isShown) {
    return undefined;
  }
  // The address can be opened again later: it is connected only while the API says so.
  const said = news === "connected" && data?.status !== "active" ? undefined : news;
  return (
    <section
      aria-labelledby={INSTAGRAM_ID}
      className="flex max-w-(--container-prose) flex-col gap-6 border-t border-border pt-8"
    >
      <InstagramHeading said={said} />
      {data === undefined ? (
        <ReadFailed error={lastError} why={why} ask={refetch} headingId={INSTAGRAM_ID} />
      ) : (
        <InstagramState studioSlug={studioSlug} connection={data} />
      )}
      {data === undefined || data.status === "none" ? undefined : (
        <DisconnectInstagram studioSlug={studioSlug} onDone={onDisconnected} />
      )}
    </section>
  );
}

export { InstagramCard };
