import type { ReactElement, SubmitEvent } from "react";
import { useCallback, useMemo, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import type { HandleFieldProps } from "@/ui/HandleField.tsx";
import { HandleField } from "@/ui/HandleField.tsx";
import { RadioGroup } from "@/ui/RadioGroup.tsx";
import { TextField } from "@/ui/TextField.tsx";

import type { PollVoteInput, PublicPoll, VoteAnswer } from "./publicPoll.ts";

/** The longest name the API takes. */
const NAME_MAX = 80;

interface Errors {
  option?: string | undefined;
  handle?: string | undefined;
  name?: string | undefined;
  /** A failure that belongs to no field: too many votes, or no answer. */
  form?: string | undefined;
}

const NO_ERRORS: Errors = {};

/** What an unknown visitor typed, trimmed; an empty name is left out. */
function voteOf(optionId: string, handle: string, name: string): PollVoteInput {
  const typedName = name.trim();
  return { optionId, handle: handle.trim(), ...(typedName === "" ? {} : { name: typedName }) };
}

/** What stops `input` from being sent, per field; `NO_ERRORS` itself when nothing does. */
function problemsOf(input: PollVoteInput, known: boolean): Errors {
  const option = input.optionId === "" ? m.public_poll_error_option() : undefined;
  const handle = !known && (input.handle ?? "").replace(/^@/u, "") === "" ? m.public_poll_error_handle() : undefined;
  const name = (input.name ?? "").length > NAME_MAX ? m.public_poll_error_name() : undefined;
  return option === undefined && handle === undefined && name === undefined ? NO_ERRORS : { option, handle, name };
}

/** Where the API's refusal goes: on the field it names, or above the button. */
function errorsOf(code: string): Errors {
  if (code === "invalid_instagram") {
    return { handle: m.public_poll_error_handle_invalid() };
  }
  if (code === "invalid_voter_name") {
    return { name: m.public_poll_error_name() };
  }
  if (code === "invalid_option") {
    return { option: m.public_poll_error_option() };
  }
  return { form: code === "too_many_votes" ? m.public_poll_error_too_many() : m.public_poll_error_failed() };
}

/** Who is voting, for a visitor who came by their personal link: no fields to fill in. */
function KnownVoter({ firstName }: { firstName: string | undefined }): ReactElement {
  return (
    <div className="flex flex-col gap-1">
      <p className="text-base">
        {firstName === undefined ? m.public_poll_voting_known() : m.public_poll_voting_as({ name: firstName })}
      </p>
      <p className="text-sm text-muted-foreground">{m.public_poll_known_hint()}</p>
    </div>
  );
}

/** The Instagram handle of a visitor the studio does not know. Below it, always, who sees the vote. */
function VoterHandle(props: Pick<HandleFieldProps, "error" | "onChange" | "value">): ReactElement {
  const { value, onChange, error } = props;
  return (
    <HandleField
      label={m.public_poll_handle_label()}
      name="handle"
      value={value}
      onChange={onChange}
      error={error}
      description={m.public_poll_handle_hint()}
    />
  );
}

interface VoteFormProps {
  poll: PublicPoll;
  /** Sends the vote; the form shows what the API refuses. */
  vote: (input: PollVoteInput) => Promise<VoteAnswer>;
  onVoted: () => void;
  /** The poll closed while the page was open. */
  onClosed: () => void;
  /** The poll, or the studio, is gone. */
  onGone: () => void;
  /** Loads the poll again: the visitor's personal link stopped working after the page loaded. */
  onReload: () => void;
}

/**
 * The poll's options and, for someone the studio does not know, an Instagram handle and an optional
 * name. Nothing is sent until an option is chosen and, when one is needed, a handle is typed.
 */
function VoteForm({ poll, vote, onVoted, onClosed, onGone, onReload }: VoteFormProps): ReactElement {
  const { known } = poll.visitor;
  const [optionId, setOptionId] = useState("");
  const [handle, setHandle] = useState("");
  const [name, setName] = useState("");
  const [errors, setErrors] = useState<Errors>({});
  const [pending, setPending] = useState(false);
  const options = useMemo(
    () => poll.options.map((option) => ({ value: option.id, label: option.label })),
    [poll.options],
  );

  const send = useCallback(
    async (input: PollVoteInput) => {
      setPending(true);
      const answer = await vote(input);
      setPending(false);
      if (answer.ok) {
        onVoted();
      } else if (answer.code === "poll_closed") {
        onClosed();
      } else if (answer.code === "poll_not_found" || answer.code === "studio_not_found") {
        onGone();
      } else if (known && answer.code === "invalid_instagram") {
        // The link died between load and vote: the API wants a handle this form has no field for. Loading
        // the poll again comes back unknown, with the handle fields.
        onReload();
      } else {
        setErrors(errorsOf(answer.code));
      }
    },
    [vote, known, onVoted, onClosed, onGone, onReload],
  );
  const submit = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      if (pending) {
        return;
      }
      const input = known ? { optionId } : voteOf(optionId, handle, name);
      const found = problemsOf(input, known);
      setErrors(found);
      if (found === NO_ERRORS) {
        void send(input);
      }
    },
    [pending, handle, name, optionId, known, send],
  );

  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-6">
      <RadioGroup
        isStacked
        label={m.public_poll_options_label()}
        value={optionId}
        onChange={setOptionId}
        options={options}
        error={errors.option}
      />
      {known ? (
        <KnownVoter firstName={poll.visitor.firstName} />
      ) : (
        <>
          <VoterHandle value={handle} onChange={setHandle} error={errors.handle} />
          <TextField
            label={m.public_poll_name_label()}
            name="name"
            autoComplete="given-name"
            value={name}
            onChange={setName}
            error={errors.name}
          />
        </>
      )}
      {errors.form !== undefined && <ErrorNote>{errors.form}</ErrorNote>}
      <Button type="submit" variant="primary" className="self-start" isPending={pending}>
        {m.public_poll_submit()}
      </Button>
    </form>
  );
}

export { VoteForm };
