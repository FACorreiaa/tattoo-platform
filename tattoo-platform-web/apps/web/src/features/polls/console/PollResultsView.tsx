import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { clientsKey } from "@/features/clients/clientQueries.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { PollLoadState } from "./PollLoadState.tsx";
import type { PollVoter } from "./pollQueries.ts";
import { addVoterAsClient, canAddAsClient, pollFailureMessage, pollsKey, resultsQuery } from "./pollQueries.ts";

const SECTION_TITLE = "text-xl font-semibold";

interface VoterRowProps {
  studioSlug: string;
  pollId: string;
  voter: PollVoter;
  optionLabel: string;
}

/** " @handle · escolheu X": what follows the name. */
function describe({ handle }: PollVoter, optionLabel: string): string {
  const chose = m.poll_voter_chose({ option: optionLabel });
  return handle === undefined ? ` · ${chose}` : ` @${handle} · ${chose}`;
}

function ClientLink({ clientId }: { clientId: string }): ReactElement {
  const params = useMemo(() => ({ clientId }), [clientId]);
  return (
    <Link
      to="/app/clients/$clientId"
      params={params}
      className="min-h-11 content-center text-base font-medium text-primary-text underline"
    >
      {m.poll_voter_client()}
    </Link>
  );
}

/** A voter: name, @handle, their option, and "Adicionar como cliente" or the client they already are. */
function VoterRow({ studioSlug, pollId, voter, optionLabel }: VoterRowProps): ReactElement {
  const queryClient = useQueryClient();
  const add = useMutation({
    mutationFn: (handle: string) => addVoterAsClient(pollId, handle),
    onSuccess: async () => {
      void queryClient.invalidateQueries({ queryKey: clientsKey(studioSlug) });
      await queryClient.invalidateQueries({ queryKey: pollsKey(studioSlug) });
    },
  });
  const { mutate } = add;
  const press = useCallback(() => {
    if (voter.handle !== undefined) {
      mutate(voter.handle);
    }
  }, [mutate, voter.handle]);
  return (
    <li className="flex flex-col gap-2 py-3">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <span className="min-w-0 flex-1 text-base break-words">
          <span className="font-semibold">{voter.name}</span>
          <span className="text-muted-foreground">{describe(voter, optionLabel)}</span>
        </span>
        {canAddAsClient(voter) ? (
          <Button isPending={add.isPending} onPress={press}>
            {m.poll_voter_add()}
          </Button>
        ) : undefined}
        {voter.clientId === undefined ? undefined : <ClientLink clientId={voter.clientId} />}
      </div>
      {add.isError && !isStudioSwitch(add.error) ? (
        <ErrorNote>{pollFailureMessage(add.error, () => m.poll_voter_add_failed())}</ErrorNote>
      ) : undefined}
    </li>
  );
}

/** The votes per option and who voted, for an open or a closed poll. */
function PollResultsView({ studioSlug, pollId }: { studioSlug: string; pollId: string }): ReactElement {
  const results = useQuery(resultsQuery(studioSlug, pollId));
  if (results.isPending || results.isError) {
    return <PollLoadState isPending={results.isPending} error={results.error} failed={m.poll_results_failed} />;
  }
  const labels = new Map(results.data.options.map(({ id, label }) => [id, label]));
  return (
    <section aria-labelledby="poll-results" className="flex max-w-(--container-prose) flex-col gap-6">
      <h2 id="poll-results" className={SECTION_TITLE}>
        {m.poll_results_title()}
      </h2>
      <ul aria-label={m.poll_results_options()} className="flex flex-col divide-y divide-border border-y border-border">
        {results.data.options.map((option) => (
          <li key={option.id} className="flex min-h-11 items-center justify-between gap-4 py-2 text-base">
            <span className="min-w-0 break-words">{option.label}</span>
            <span className="font-semibold tabular-nums">{option.votes}</span>
          </li>
        ))}
      </ul>
      <h3 className="text-base font-semibold">{m.poll_voters_title()}</h3>
      {results.data.voters.length === 0 ? (
        <p className="text-base text-muted-foreground">{m.poll_voters_empty()}</p>
      ) : (
        <ul aria-label={m.poll_voters_title()} className="divide-y divide-border border-y border-border">
          {results.data.voters.map((voter, index) => (
            <VoterRow
              // A voter has no id of their own: the list is the API's, in order, and is read again whole.
              // oxlint-disable-next-line react/no-array-index-key
              key={`${voter.handle ?? voter.clientId ?? voter.name}-${index}`}
              studioSlug={studioSlug}
              pollId={pollId}
              voter={voter}
              optionLabel={labels.get(voter.optionId) ?? ""}
            />
          ))}
        </ul>
      )}
    </section>
  );
}

export { PollResultsView };
