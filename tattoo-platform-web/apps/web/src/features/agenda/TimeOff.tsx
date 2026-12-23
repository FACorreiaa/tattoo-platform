import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useRef } from "react";

import { LoadState } from "@/features/campaigns/LoadState.tsx";
import { m } from "@/paraglide/messages.js";

import { timeOffQuery } from "./agendaQueries.ts";
import { TimeOffForm } from "./TimeOffForm.tsx";
import { TimeOffRow } from "./TimeOffRow.tsx";

interface TimeOffProps {
  studioSlug: string;
  artistId: string;
  canEdit: boolean;
}

/** An artist's time off in the coming six weeks, which is as far as the API lists at once, and the form that adds more. */
function TimeOff({ studioSlug, artistId, canEdit }: TimeOffProps): ReactElement {
  const headingId = `time-off-${artistId}`;
  const heading = useRef<HTMLHeadingElement>(null);
  const { data, isPending, error } = useQuery(timeOffQuery(studioSlug));
  const blocks = data?.blocks.filter((block) => block.artistId === artistId) ?? [];
  return (
    <section aria-labelledby={headingId} className="flex flex-col gap-6">
      <div className="flex flex-col gap-2">
        <h3 id={headingId} ref={heading} tabIndex={-1} className="text-xl font-semibold">
          {m.agenda_time_off()}
        </h3>
        <p className="text-sm text-muted-foreground">{m.agenda_time_off_range()}</p>
      </div>
      {data === undefined ? (
        <LoadState isPending={isPending} error={error} failed={m.agenda_time_off_failed} />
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
                  timeZone={data.timeZone}
                  canEdit={canEdit}
                  headingRef={heading}
                />
              ))}
            </ul>
          )}
          {canEdit ? <TimeOffForm studioSlug={studioSlug} artistId={artistId} timeZone={data.timeZone} /> : undefined}
        </>
      )}
    </section>
  );
}

export { TimeOff };
