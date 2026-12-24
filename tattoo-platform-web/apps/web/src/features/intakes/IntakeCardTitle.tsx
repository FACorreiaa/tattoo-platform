import type { ReactElement } from "react";

import { StatusBadge } from "@/ui/StatusBadge.tsx";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import type { Intake } from "./intakeQueries.ts";
import { receivedLabel } from "./intakeText.ts";
import { STATUS_BADGES, STATUS_LABELS } from "./statusFilter.ts";

/** Who asks, where the request stands and when it came in. */
function IntakeCardTitle({ intake }: { intake: Intake }): ReactElement {
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className={`${CONSOLE_TITLE} min-w-0`}>{intake.name}</h1>
        <StatusBadge state={STATUS_BADGES[intake.status]}>{STATUS_LABELS[intake.status]()}</StatusBadge>
      </div>
      <p className="text-sm text-muted-foreground">{receivedLabel(intake.createdAt)}</p>
    </div>
  );
}

export { IntakeCardTitle };
