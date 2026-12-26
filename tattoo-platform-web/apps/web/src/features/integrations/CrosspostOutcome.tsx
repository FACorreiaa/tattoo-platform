import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import type { Crosspost } from "./instagramQueries.ts";
import { CROSSPOST_ERRORS } from "./instagramQueries.ts";
import { LINK } from "./linkStyle.ts";
import { WarningNote } from "./WarningNote.tsx";

/** What became of the post at Instagram, in words. */
function CrosspostOutcome({ crosspost: { state, permalink, errorCode } }: { crosspost: Crosspost }): ReactElement {
  if (state === "sending") {
    return <p>{m.instagram_sending()}</p>;
  }
  if (state === "failed") {
    return (
      <WarningNote>
        <p>{CROSSPOST_ERRORS[errorCode ?? "refused"]()}</p>
      </WarningNote>
    );
  }
  return (
    <div className="flex flex-col gap-2">
      <p>{m.instagram_published()}</p>
      {permalink === undefined ? undefined : (
        <a href={permalink} target="_blank" rel="noopener noreferrer" className={LINK}>
          {m.instagram_view()}
        </a>
      )}
      <p className="text-muted-foreground">{m.instagram_stays()}</p>
    </div>
  );
}

export { CrosspostOutcome };
