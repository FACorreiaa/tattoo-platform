import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible.tsx";
import { formatDay } from "@/features/vip/vipFormat.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { ConsentChannel, ConsentRecord } from "./consentQueries.ts";
import {
  CHANNEL_LABELS,
  CONSENT_CHANNELS,
  consentFailureMessage,
  consentsQuery,
  proofText,
  STATUS_LABELS,
} from "./consentQueries.ts";
import { RecordConsentDialog } from "./RecordConsentDialog.tsx";

/** 20 px, 1.5 px stroke, `currentColor`: a tick in a circle for granted, a bar for withdrawn. */
function StatusIcon({ granted }: { granted: boolean }): ReactElement {
  return (
    <svg
      aria-hidden="true"
      className="size-5 shrink-0"
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
      viewBox="0 0 20 20"
    >
      <circle cx="10" cy="10" r="7.25" />
      <path d={granted ? "m6.75 10.25 2.25 2.25 4.25-4.75" : "M6.75 10h6.5"} />
    </svg>
  );
}

/** The record's status with its icon and words (never colour alone), and when it was recorded. */
function StatusLine({ record }: { record: ConsentRecord }): ReactElement {
  const granted = record.status === "granted";
  return (
    <p
      className={
        granted
          ? "flex items-start gap-2 text-base text-success"
          : "flex items-start gap-2 text-base text-muted-foreground"
      }
    >
      <StatusIcon granted={granted} />
      <span>{m.consent_status_on({ status: STATUS_LABELS[record.status](), date: formatDay(record.createdAt) })}</span>
    </p>
  );
}

function ChannelRow({
  channel,
  record,
  studioSlug,
  clientId,
}: {
  channel: ConsentChannel;
  record: ConsentRecord | undefined;
  studioSlug: string;
  clientId: string;
}): ReactElement {
  return (
    <li className="flex flex-col gap-3 py-4 sm:flex-row sm:items-start sm:justify-between">
      <div className="flex flex-col gap-1">
        <h3 className="text-base font-semibold">{CHANNEL_LABELS[channel]()}</h3>
        {record === undefined ? (
          <p className="text-base text-muted-foreground">{m.consent_none()}</p>
        ) : (
          <>
            <StatusLine record={record} />
            <p className="text-sm break-words text-muted-foreground">
              {m.consent_proof_line({ proof: proofText(record.proof) })}
            </p>
          </>
        )}
      </div>
      <RecordConsentDialog studioSlug={studioSlug} clientId={clientId} channel={channel} />
    </li>
  );
}

function History({ records }: { records: ConsentRecord[] }): ReactElement {
  return (
    <Collapsible className="flex flex-col gap-3">
      <h3 className="text-base font-semibold">
        <CollapsibleTrigger asChild>
          <Button variant="ghost">{m.consent_history({ count: String(records.length) })}</Button>
        </CollapsibleTrigger>
      </h3>
      <CollapsibleContent>
        <ol className="divide-y divide-border">
          {records.map((record) => (
            <li key={record.id} className="flex flex-col gap-1 py-3 text-sm text-muted-foreground">
              <span className="text-foreground">
                {m.consent_history_line({
                  channel: CHANNEL_LABELS[record.channel](),
                  status: STATUS_LABELS[record.status](),
                  date: formatDay(record.createdAt),
                })}
              </span>
              <span className="break-words">{m.consent_proof_line({ proof: proofText(record.proof) })}</span>
              <span>{m.consent_wording_version({ version: record.wordingVersion })}</span>
            </li>
          ))}
        </ol>
      </CollapsibleContent>
    </Collapsible>
  );
}

interface ConsentPanelProps {
  studioSlug: string;
  clientId: string;
}

/**
 * The client's consent per channel: the current state with its date and proof, a way to record a new
 * decision, and the full history behind a disclosure. Every member sees it and may record, a guest
 * included (the API scopes a guest to their assigned clients).
 */
function ConsentPanel({ studioSlug, clientId }: ConsentPanelProps): ReactElement {
  const answer = useQuery(consentsQuery(studioSlug, clientId));
  return (
    <section aria-labelledby="client-consent" className="flex flex-col gap-4">
      <h2 id="client-consent" className="text-xl font-semibold">
        {m.consent_title()}
      </h2>
      {answer.isPending ? <output className="text-base text-muted-foreground">{m.common_loading()}</output> : undefined}
      {answer.isError && !isStudioSwitch(answer.error) ? (
        <ErrorNote>{consentFailureMessage(answer.error, () => m.consent_failed())}</ErrorNote>
      ) : undefined}
      {answer.isSuccess ? (
        <>
          <ul className="divide-y divide-border border-y border-border">
            {CONSENT_CHANNELS.map((channel) => (
              <ChannelRow
                key={channel}
                channel={channel}
                record={answer.data.current[channel]}
                studioSlug={studioSlug}
                clientId={clientId}
              />
            ))}
          </ul>
          {answer.data.history.items.length > 0 ? <History records={answer.data.history.items} /> : undefined}
        </>
      ) : undefined}
    </section>
  );
}

export type { ConsentPanelProps };
export { ConsentPanel };
