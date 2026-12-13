import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { Checkbox } from "@/ui/Checkbox.tsx";
import { DateField } from "@/ui/DateField.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { TextField } from "@/ui/TextField.tsx";

import { InviteOutcome } from "./InviteOutcome.tsx";
import { errorAt, useInvite } from "./useInvite.ts";

/**
 * Invites a guest artist: email, name, first and last day, and whether to announce the spot on the
 * studio's page. Below the button, a live region says how it went.
 */
function InviteGuestForm({ studioSlug }: { studioSlug: string }): ReactElement {
  const { draft, change, submit, problem, outcome, isPending } = useInvite(studioSlug);
  const {
    email: typeEmail,
    guestName: typeName,
    startsOn: pickStart,
    endsOn: pickEnd,
    announce: tickAnnounce,
  } = change;
  return (
    <form noValidate onSubmit={submit} className="flex max-w-(--container-prose) flex-col gap-6">
      <TextField
        type="email"
        autoComplete="off"
        isRequired
        label={m.invite_email_label()}
        value={draft.email}
        onChange={typeEmail}
        error={errorAt(problem, "email")}
      />
      <TextField
        autoComplete="off"
        isRequired
        label={m.invite_name_label()}
        value={draft.guestName}
        onChange={typeName}
        error={errorAt(problem, "guestName")}
      />
      <div className="grid gap-6 sm:grid-cols-2">
        <DateField
          label={m.invite_starts_label()}
          value={draft.startsOn}
          onChange={pickStart}
          error={errorAt(problem, "startsOn")}
        />
        <DateField
          label={m.invite_ends_label()}
          value={draft.endsOn}
          onChange={pickEnd}
          error={errorAt(problem, "endsOn")}
        />
      </div>
      <Checkbox label={m.invite_announce_label()} isSelected={draft.announce} onChange={tickAnnounce} />
      {problem?.field === "form" ? <ErrorNote>{problem.message}</ErrorNote> : undefined}
      <div>
        <Button type="submit" variant="primary" isPending={isPending}>
          {m.invite_submit()}
        </Button>
      </div>
      <div aria-live="polite">{outcome === undefined ? undefined : <InviteOutcome outcome={outcome} />}</div>
    </form>
  );
}

export { InviteGuestForm };
