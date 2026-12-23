import { useNavigate } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback } from "react";

import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group.tsx";
import { formatNumber } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";

import type { IntakeCounts, IntakeStatus } from "./intakeQueries.ts";
import { FILTER_LABELS, searchFor, STATUSES, statusOf } from "./statusFilter.ts";

interface IntakeStatusFilterProps {
  status: IntakeStatus;
  /** How many requests each status has, once known. */
  counts: IntakeCounts | undefined;
}

/** One toggle per status with its count. The choice goes to the address, so the browser's back undoes it. */
function IntakeStatusFilter({ status, counts }: IntakeStatusFilterProps): ReactElement {
  const navigate = useNavigate();
  const change = useCallback(
    (key: string) => {
      // Radix sends "" when the pressed item is pressed again; the filter never goes empty.
      const next = statusOf(key);
      if (next !== undefined) {
        void navigate({ to: "/app/intakes", search: searchFor(next), resetScroll: false });
      }
    },
    [navigate],
  );
  return (
    <ToggleGroup
      type="single"
      variant="outline"
      aria-label={m.inbox_filter_label()}
      value={status}
      onValueChange={change}
    >
      {STATUSES.map((option) => (
        <ToggleGroupItem key={option} value={option}>
          {`${FILTER_LABELS[option]()} `}
          {counts === undefined ? undefined : (
            <span className="font-normal text-muted-foreground">{formatNumber(counts[option])}</span>
          )}
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  );
}

export { IntakeStatusFilter };
