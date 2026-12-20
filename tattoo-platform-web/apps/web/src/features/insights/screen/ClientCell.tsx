import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { TableCell } from "@/components/ui/table.tsx";

import type { EngagementItem } from "./overviewQueries.ts";

interface ClientCellProps {
  item: EngagementItem;
  /** A line under the name, such as when the client was last seen. */
  note?: string | undefined;
}

/** The client's name, a link to their page, with their VIP tier and the note under it when there are any. */
function ClientCell({ item, note }: ClientCellProps): ReactElement {
  const params = useMemo(() => ({ clientId: item.clientId }), [item.clientId]);
  const tier = item.tier ?? "";
  return (
    <TableCell className="whitespace-normal">
      <Link
        to="/app/clients/$clientId"
        params={params}
        className="inline-flex min-h-11 items-center break-words text-foreground underline underline-offset-4"
      >
        {item.name}
      </Link>
      {tier === "" ? undefined : <span className="block text-sm text-muted-foreground">{tier}</span>}
      {note === undefined ? undefined : <span className="block text-sm text-muted-foreground">{note}</span>}
    </TableCell>
  );
}

export type { ClientCellProps };
export { ClientCell };
