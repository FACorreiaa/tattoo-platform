import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { useIsGuest } from "@/features/session/activeSession.ts";
import { formatAgo } from "@/features/vip/vipFormat.ts";
import { ZONE_LABELS } from "@/lib/intakeTerms.ts";

import type { IntakeSummary, MediaRef } from "./intakeQueries.ts";
import { sizeLabel } from "./intakeText.ts";
import { searchFor } from "./statusFilter.ts";

const THUMB = "size-14 shrink-0 rounded-sm bg-card object-cover";

/** The request's croqui or first image, or a plain tile while it has none ready. The row's words name it. */
function Thumb({ image }: { image: MediaRef | undefined }): ReactElement {
  const source = image?.sources[0];
  return source === undefined ? (
    <span aria-hidden="true" className={THUMB} />
  ) : (
    <img src={source.url} width={source.width} height={source.height} alt="" loading="lazy" className={THUMB} />
  );
}

/** "Fineline · Antebraço · ~14 cm · Rita Ink", without the style when the visitor had none in mind, or `artist`. */
function factsOf({ styleName, zone, widthCm }: IntakeSummary, artist: string | undefined): string {
  return [styleName, ZONE_LABELS[zone](), sizeLabel(widthCm), artist].filter((part) => part !== undefined).join(" · ");
}

interface IntakeRowProps {
  intake: IntakeSummary;
  /** The first row of the page just added: it takes focus, which "Ver mais" may have lost. */
  takesFocus?: boolean | undefined;
}

/** One request: its image, who asks, what for, and how long ago. The whole row opens the card. */
function IntakeRow({ intake, takesFocus = false }: IntakeRowProps): ReactElement {
  // A guest has only their own.
  const artist = useIsGuest() ? undefined : intake.artistName;
  const params = useMemo(() => ({ intakeId: intake.id }), [intake.id]);
  // The card's way back returns to the filter that the request was found under.
  const search = useMemo(() => searchFor(intake.status), [intake.status]);
  const focus = useCallback(
    (link: HTMLAnchorElement | null) => {
      if (takesFocus) {
        link?.focus();
      }
    },
    [takesFocus],
  );
  return (
    <li>
      <Link
        ref={focus}
        to="/app/intakes/$intakeId"
        params={params}
        search={search}
        className="group flex min-h-14 items-center gap-4 py-3 transition-colors duration-fast ease-out hover:bg-card"
      >
        <Thumb image={intake.thumbnail} />
        <span className="flex min-w-0 flex-1 flex-col gap-1">
          <span className="text-base font-semibold wrap-anywhere text-foreground group-hover:text-primary-text">
            {intake.name}
          </span>
          <span className="text-sm wrap-anywhere text-muted-foreground">{factsOf(intake, artist)}</span>
        </span>
        <span className="shrink-0 text-sm text-muted-foreground">{formatAgo(intake.createdAt)}</span>
      </Link>
    </li>
  );
}

export { IntakeRow };
