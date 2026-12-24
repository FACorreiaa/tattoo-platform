import type { ReactElement } from "react";

import { RequestFacts } from "./RequestFacts.tsx";
import type { RowButtonsProps } from "./RowButtons.tsx";
import { RowButtons } from "./RowButtons.tsx";
import { whenText } from "./sessionText.ts";
import { useRereadAtZero } from "./useRereadAtZero.ts";

interface RequestRowProps extends RowButtonsProps {
  studioSlug: string;
  /** Whose agenda it is for, where that is not plain. */
  artist: string | undefined;
}

/** One request with its two answers, for as long as the API has it, whatever this device's clock says. */
function RequestRow({
  studioSlug,
  request,
  zone,
  artist,
  fateOf,
  answered,
  failed,
  onDecline,
}: RequestRowProps): ReactElement {
  useRereadAtZero(studioSlug, request);
  return (
    <li className="flex flex-col gap-3 py-4">
      <RequestFacts request={request} when={whenText(request, zone.timeZone, zone.today)} artist={artist} />
      <RowButtons
        request={request}
        zone={zone}
        fateOf={fateOf}
        answered={answered}
        failed={failed}
        onDecline={onDecline}
      />
    </li>
  );
}

export type { RequestRowProps };
export { RequestRow };
