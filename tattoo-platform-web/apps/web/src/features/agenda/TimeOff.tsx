import type { ReactElement } from "react";
import { useRef } from "react";

import { LoadState } from "@/features/campaigns/LoadState.tsx";
import { m } from "@/paraglide/messages.js";

import { MoreTimeOff } from "./MoreTimeOff.tsx";
import { formatLastDay } from "./timeOffForm.ts";
import { TimeOffForm } from "./TimeOffForm.tsx";
import { TimeOffRow } from "./TimeOffRow.tsx";
import { useTimeOffPages } from "./useTimeOffPages.ts";

interface TimeOffProps {
  studioSlug: string;
  artistId: string;
  canEdit: boolean;
}

/** An artist's time off, the coming six weeks and then six more each time, and the form that adds more. */
function TimeOff({ studioSlug, artistId, canEdit }: TimeOffProps): ReactElement {
  const headingId = `time-off-${artistId}`;
  const heading = useRef<HTMLHeadingElement>(null);
  const pages = useTimeOffPages(studioSlug, artistId);
  const { blocks, last, focusId } = pages;
  return (
    <section aria-labelledby={headingId} className="flex flex-col gap-6">
      <div className="flex flex-col gap-2">
        <h3 id={headingId} ref={heading} tabIndex={-1} className="text-xl font-semibold">
          {m.agenda_time_off()}
        </h3>
        {last === undefined ? undefined : (
          // An `output`, so that six more weeks are announced even when there is no time off in them.
          <output className="text-sm text-muted-foreground">
            {m.agenda_time_off_until({ day: formatLastDay(last.until, last.timeZone) })}
          </output>
        )}
      </div>
      {blocks === undefined || last === undefined ? (
        <LoadState isPending={pages.isPending} error={pages.error} failed={m.agenda_time_off_failed} />
      ) : (
        <>
          {blocks.length === 0 ? (
            <p className="text-base text-muted-foreground">{m.agenda_time_off_empty()}</p>
          ) : (
            <ul aria-labelledby={headingId} className="border-t border-border">
              {blocks.map((block) => (
                <TimeOffRow
                  key={block.id}
                  studioSlug={studioSlug}
                  block={block}
                  timeZone={last.timeZone}
                  canEdit={canEdit}
                  takesFocus={block.id === focusId}
                  headingRef={heading}
                />
              ))}
            </ul>
          )}
          <MoreTimeOff pages={pages} />
          {canEdit ? <TimeOffForm studioSlug={studioSlug} artistId={artistId} timeZone={last.timeZone} /> : undefined}
        </>
      )}
    </section>
  );
}

export { TimeOff };
