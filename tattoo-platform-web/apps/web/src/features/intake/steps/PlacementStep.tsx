import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { SIDES, VIEWS } from "@/features/intake/answers.ts";
import { declineFor } from "@/features/intake/decline.ts";
import { declineReason, optionsOf } from "@/features/intake/labels.ts";
import type { StepProps } from "@/features/intake/stepProps.ts";
import { zonesOf } from "@/features/intake/zones.ts";
import type { BodySide, BodyView } from "@/lib/intakeTerms.ts";
import { SIDE_LABELS, VIEW_LABELS, ZONE_LABELS, ZONES } from "@/lib/intakeTerms.ts";
import { m } from "@/paraglide/messages.js";
import { ChipGroup } from "@/ui/ChipGroup.tsx";
import { Select } from "@/ui/Select.tsx";

/** Where on the body: the view, a zone that view shows, and the side. */
function PlacementStep({ intake, answers, errors, onChange }: StepProps): ReactElement {
  const { view, zone, side } = answers;
  const views = useMemo(() => optionsOf(VIEWS, VIEW_LABELS), []);
  const sides = useMemo(() => optionsOf(SIDES, SIDE_LABELS), []);
  const zones = useMemo(
    () => [
      { value: "", label: view === "" ? m.intake_zone_first() : m.intake_zone_choose() },
      ...optionsOf(zonesOf(view), ZONE_LABELS),
    ],
    [view],
  );
  const changeView = useCallback(
    (next: "" | BodyView) => {
      // A zone the new view does not show is asked again.
      const kept = zonesOf(next).find((shown) => shown === zone) ?? "";
      onChange({ view: next, zone: kept });
    },
    [onChange, zone],
  );
  const changeZone = useCallback(
    (next: string) => {
      onChange({ zone: ZONES.find((candidate) => candidate === next) ?? "" });
    },
    [onChange],
  );
  const changeSide = useCallback(
    (next: "" | BodySide) => {
      onChange({ side: next });
    },
    [onChange],
  );
  const declined = zone === "" ? undefined : declineFor(intake, { zone });
  return (
    <>
      <ChipGroup label={m.intake_view_label()} value={view} onChange={changeView} options={views} error={errors.view} />
      <Select
        label={m.intake_zone_label()}
        name="zone"
        value={zone}
        onChange={changeZone}
        options={zones}
        isDisabled={view === ""}
        error={errors.zone ?? (declined && declineReason(declined, { zone, minSessionCents: intake.minSessionCents }))}
      />
      <ChipGroup label={m.intake_side_label()} value={side} onChange={changeSide} options={sides} error={errors.side} />
    </>
  );
}

export { PlacementStep };
