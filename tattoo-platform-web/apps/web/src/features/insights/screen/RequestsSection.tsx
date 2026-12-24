import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { NoRequests } from "./NoRequests.tsx";
import { RequestNumbers } from "./RequestNumbers.tsx";
import { hasRequests } from "./requestRows.ts";
import { requestsQuery } from "./requestsQuery.ts";

/**
 * "Pedidos": what became of the tattoo requests sent with the public form (`getInsightsRequests`). It asks and
 * fails on its own, so it shows in a studio with no client activity yet, which is where a new one starts.
 */
function RequestsSection({ studioSlug }: { studioSlug: string }): ReactElement {
  const requests = useQuery(requestsQuery(studioSlug));
  useRecheckWhenLost(requests.error);
  return (
    <section aria-labelledby="insights-requests" className="flex flex-col gap-6">
      <h2 id="insights-requests" className="text-xl font-semibold">
        {m.insights_requests_title()}
      </h2>
      {requests.isPending ? (
        <output className="text-base text-muted-foreground">{m.common_loading()}</output>
      ) : undefined}
      {/* A studio switched in another tab is said once, by the console's notice. */}
      {requests.isError && !isStudioSwitch(requests.error) ? (
        <ErrorNote>{m.insights_requests_failed()}</ErrorNote>
      ) : undefined}
      {requests.isSuccess && hasRequests(requests.data) ? <RequestNumbers requests={requests.data} /> : undefined}
      {requests.isSuccess && !hasRequests(requests.data) ? <NoRequests studioSlug={studioSlug} /> : undefined}
    </section>
  );
}

export { RequestsSection };
