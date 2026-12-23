import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";

import { searchFor, useStatusFilter } from "./statusFilter.ts";

/** Back to the inbox, with the filter that the card was opened from. */
function IntakeBackLink(): ReactElement {
  const status = useStatusFilter();
  const search = useMemo(() => searchFor(status), [status]);
  return (
    <Link
      to="/app/intakes"
      search={search}
      className="inline-flex min-h-11 items-center self-start font-medium text-primary-text underline-offset-4 transition-colors duration-fast ease-out hover:underline"
    >
      {m.inbox_back()}
    </Link>
  );
}

export { IntakeBackLink };
