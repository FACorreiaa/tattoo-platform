import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useEffect, useMemo, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import type { SelectOption } from "@/ui/Select.tsx";
import { Select } from "@/ui/Select.tsx";

import type { StudioMember } from "./clientQueries.ts";
import {
  clientQuery,
  describeMember,
  failureMessage,
  isSessionLost,
  isStudioSwitch,
  membersQuery,
  setArtist,
} from "./clientQueries.ts";

interface Change {
  userId: string;
  assigned: boolean;
}

/** An assigned artist: email in `foreground`, role (and a guest's spot days) in `muted-foreground`. */
function ArtistRow({ artist, children }: { artist: StudioMember; children?: ReactElement | undefined }): ReactElement {
  return (
    <li className="flex min-h-14 flex-wrap items-center justify-between gap-x-4 gap-y-2 py-3">
      <span className="flex flex-col gap-1">
        <span className="text-base break-all text-foreground">{artist.email}</span>
        <span className="text-sm text-muted-foreground">{describeMember(artist)}</span>
      </span>
      {children}
    </li>
  );
}

/** The artists assigned to a client, as a guest sees them: nothing to change. */
function ArtistList({ artists }: { artists: readonly StudioMember[] }): ReactElement {
  if (artists.length === 0) {
    return <p className="text-base text-muted-foreground">{m.client_artists_empty()}</p>;
  }
  return (
    <ul className="divide-y divide-border border-y border-border">
      {artists.map((artist) => (
        <ArtistRow key={artist.userId} artist={artist} />
      ))}
    </ul>
  );
}

interface RemoveProps {
  userId: string;
  email: string;
  pending: boolean;
  onRemove: (change: Change) => void;
}

function RemoveButton({ userId, email, pending, onRemove }: RemoveProps): ReactElement {
  const remove = useCallback(() => {
    onRemove({ userId, assigned: false });
  }, [onRemove, userId]);
  return (
    <Button variant="ghost" aria-label={m.client_unassign_named({ email })} isPending={pending} onPress={remove}>
      {m.client_unassign()}
    </Button>
  );
}

interface AssignArtistsProps {
  studioSlug: string;
  clientId: string;
  artists: readonly StudioMember[];
  onSessionLost?: (() => void) | undefined;
}

/** Assigning and removing, and what to say when either is refused. */
function useArtistChange({ studioSlug, clientId, onSessionLost }: AssignArtistsProps): {
  change: (change: Change) => void;
  pending: Change | undefined;
  problem: string | undefined;
} {
  const queryClient = useQueryClient();
  const [problem, setProblem] = useState<string | undefined>(undefined);
  const mutation = useMutation({
    mutationFn: ({ userId, assigned }: Change) => setArtist(clientId, userId, assigned),
    onMutate: () => {
      setProblem(undefined);
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: clientQuery(studioSlug, clientId).queryKey }),
    onError: (error) => {
      if (isSessionLost(error)) {
        onSessionLost?.();
      }
      // A studio switched in another tab is said once, by the console's notice.
      setProblem(isStudioSwitch(error) ? undefined : failureMessage(error, () => m.client_assign_failed()));
    },
  });
  const { mutate } = mutation;
  const change = useCallback(
    (next: Change) => {
      mutate(next);
    },
    [mutate],
  );
  return { change, pending: mutation.isPending ? mutation.variables : undefined, problem };
}

interface AddProps {
  members: readonly StudioMember[];
  assigned: readonly StudioMember[];
  pending: boolean;
  onAssign: (change: Change) => void;
}

/** Picks one of the members not yet assigned; a guest's option carries their spot days. */
function AddArtist({ members, assigned, pending, onAssign }: AddProps): ReactElement {
  const [chosen, setChosen] = useState("");
  const options = useMemo((): SelectOption[] => {
    const taken = new Set(assigned.map(({ userId }) => userId));
    const free = members.filter(({ userId }) => !taken.has(userId));
    return free.length === 0
      ? []
      : [
          { value: "", label: m.client_assign_choose() },
          ...free.map((member) => ({ value: member.userId, label: `${member.email} (${describeMember(member)})` })),
        ];
  }, [assigned, members]);
  const assign = useCallback(() => {
    onAssign({ userId: chosen, assigned: true });
    setChosen("");
  }, [chosen, onAssign]);
  if (options.length === 0) {
    return <p className="text-sm text-muted-foreground">{m.client_all_assigned()}</p>;
  }
  return (
    <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
      <Select
        label={m.client_assign_label()}
        value={chosen}
        onChange={setChosen}
        options={options}
        className="sm:flex-1"
      />
      <Button variant="secondary" isDisabled={chosen === ""} isPending={pending} onPress={assign}>
        {m.client_assign_submit()}
      </Button>
    </div>
  );
}

/**
 * Staff only (the member list is): the client's artists, each with "remove", and a picker of the other
 * members to assign. The page checks the role from `/me` and shows a guest `ArtistList` instead.
 */
function AssignArtists(props: AssignArtistsProps): ReactElement {
  const { studioSlug, artists, onSessionLost } = props;
  const members = useQuery(membersQuery(studioSlug));
  const { change, pending, problem } = useArtistChange(props);
  const lost = isSessionLost(members.error);
  useEffect(() => {
    if (lost) {
      onSessionLost?.();
    }
  }, [lost, onSessionLost]);
  return (
    <div className="flex flex-col gap-6">
      {artists.length === 0 ? (
        <p className="text-base text-muted-foreground">{m.client_artists_empty()}</p>
      ) : (
        <ul className="divide-y divide-border border-y border-border">
          {artists.map((artist) => (
            <ArtistRow key={artist.userId} artist={artist}>
              <RemoveButton
                userId={artist.userId}
                email={artist.email}
                pending={pending?.userId === artist.userId && !pending.assigned}
                onRemove={change}
              />
            </ArtistRow>
          ))}
        </ul>
      )}
      {problem === undefined ? undefined : <ErrorNote>{problem}</ErrorNote>}
      {members.isError && !isStudioSwitch(members.error) ? (
        <ErrorNote>{failureMessage(members.error, () => m.client_members_failed())}</ErrorNote>
      ) : undefined}
      {members.isSuccess ? (
        <AddArtist members={members.data} assigned={artists} pending={pending?.assigned === true} onAssign={change} />
      ) : undefined}
    </div>
  );
}

export { ArtistList, AssignArtists };
