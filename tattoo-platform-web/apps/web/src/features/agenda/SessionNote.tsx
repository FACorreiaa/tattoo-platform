import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import type { AppointmentWarning } from "./sessionQueries.ts";

const WARNINGS: Readonly<Record<AppointmentWarning, () => string>> = {
  outside_hours: () => m.session_warning_hours(),
  over_busy: () => m.session_warning_busy(),
};

/** What was just done to the session, and what the API warned about its time, which stopped nothing. */
function SessionNote({ done, warnings }: { done: string; warnings: readonly AppointmentWarning[] }): ReactElement {
  return (
    <output className="flex max-w-(--container-prose) flex-col gap-1 rounded-md bg-card p-4 text-base">
      <span className="font-semibold">{done}</span>
      {warnings.map((warning) => (
        <span key={warning}>{WARNINGS[warning]()}</span>
      ))}
    </output>
  );
}

export { SessionNote };
