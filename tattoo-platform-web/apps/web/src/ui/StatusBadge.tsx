import { CircleCheckIcon, ClockIcon } from "lucide-react";
import type { ReactElement } from "react";

import { Badge } from "./Badge.tsx";

/** `good`: settled well (booked, confirmed, live). `waiting`: someone should act. `plain`: anything else. */
type StatusState = "good" | "waiting" | "plain";

/**
 * Where something stands, in the console (DESIGN.md section 8, Badge). Kept out of `Badge` so that the public
 * pages, which show plain badges, do not load the icons.
 */
function StatusBadge({ state, children }: { state: StatusState; children: string }): ReactElement {
  if (state === "plain") {
    return <Badge>{children}</Badge>;
  }
  return state === "good" ? (
    <Badge tone="success" icon={CircleCheckIcon}>
      {children}
    </Badge>
  ) : (
    <Badge tone="warning" icon={ClockIcon}>
      {children}
    </Badge>
  );
}

export type { StatusState };
export { StatusBadge };
