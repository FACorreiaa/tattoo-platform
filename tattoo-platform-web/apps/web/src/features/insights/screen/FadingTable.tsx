import type { ReactElement } from "react";

import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table.tsx";
import { CopyOutcome } from "@/features/insights/PersonalLink.tsx";
import { useCopyPersonalLink } from "@/features/insights/useCopyPersonalLink.ts";
import { formatAgo } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import { ClientCell } from "./ClientCell.tsx";
import type { EngagementItem } from "./overviewQueries.ts";

/** The client with their last visit, and the personal link. */
const FADING_COLUMNS = 2;

/** One fading client: who, when they were last seen, and "Copiar link pessoal" with what the press gave. */
function FadingRow({ item }: { item: EngagementItem }): ReactElement {
  const { copy, press } = useCopyPersonalLink(item.clientId);
  const lastAt = item.lastAt ?? "";
  return (
    <>
      <TableRow>
        <ClientCell
          item={item}
          note={lastAt === "" ? undefined : m.client_insights_last({ when: formatAgo(lastAt) })}
        />
        <TableCell className="text-end">
          <Button isPending={copy.isPending} onPress={press}>
            {m.client_link_copy()}
          </Button>
        </TableCell>
      </TableRow>
      {copy.isSuccess || copy.isError ? (
        <TableRow>
          <TableCell colSpan={FADING_COLUMNS} className="whitespace-normal">
            <CopyOutcome copy={copy} />
          </TableCell>
        </TableRow>
      ) : undefined}
    </>
  );
}

/** The fading clients, latest seen first as the API orders them, each with a personal link to send. */
function FadingTable({ items }: { items: readonly EngagementItem[] }): ReactElement {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{m.insights_col_client()}</TableHead>
          <TableHead className="text-end">{m.client_link_title()}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {items.map((item) => (
          <FadingRow key={item.clientId} item={item} />
        ))}
      </TableBody>
    </Table>
  );
}

export { FadingTable };
