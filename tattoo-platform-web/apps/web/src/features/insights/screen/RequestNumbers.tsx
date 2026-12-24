import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import { RequestFacts } from "./RequestFacts.tsx";
import { monthRows, sourceRows, styleRows, zoneRows } from "./requestRows.ts";
import type { InsightsRequests } from "./requestsQuery.ts";
import { RequestsTable } from "./RequestsTable.tsx";

/** The four ways the year's requests are split. None when the only ones left are older than a year. */
function Tables({ requests }: { requests: InsightsRequests }): ReactElement | undefined {
  const { months, sources, styles, zones } = requests;
  if (sources.length === 0) {
    return undefined;
  }
  return (
    <>
      <RequestsTable
        id="insights-requests-month"
        title={m.insights_requests_by_month()}
        subject={m.insights_col_month()}
        rows={monthRows(months)}
      />
      <RequestsTable
        id="insights-requests-source"
        title={m.insights_requests_by_source()}
        subject={m.client_source_label()}
        rows={sourceRows(sources)}
      />
      <RequestsTable
        id="insights-requests-style"
        title={m.insights_requests_by_style()}
        subject={m.insights_col_style()}
        rows={styleRows(styles)}
      />
      <RequestsTable
        id="insights-requests-zone"
        title={m.insights_requests_by_zone()}
        subject={m.insights_col_zone()}
        rows={zoneRows(zones)}
      />
      <p className="max-w-(--container-prose) text-sm text-muted-foreground">{m.insights_requests_deleted()}</p>
    </>
  );
}

/** The section's numbers: what to act on, then the tables. */
function RequestNumbers({ requests }: { requests: InsightsRequests }): ReactElement {
  return (
    <>
      <p className="max-w-(--container-prose) text-base text-muted-foreground">{m.insights_requests_lead()}</p>
      <RequestFacts requests={requests} />
      <Tables requests={requests} />
    </>
  );
}

export { RequestNumbers };
