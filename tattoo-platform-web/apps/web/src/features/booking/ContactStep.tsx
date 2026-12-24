import type { ReactElement } from "react";
import { useCallback, useState } from "react";

import type { PhoneCountry } from "@/features/intake/contact.ts";
import { KnownClient } from "@/features/intake/KnownClient.tsx";
import type { Visitor } from "@/features/visitor/getVisitor.ts";
import { m } from "@/paraglide/messages.js";
import { HandleField } from "@/ui/HandleField.tsx";
import { TextArea } from "@/ui/TextArea.tsx";
import { TextField } from "@/ui/TextField.tsx";

import type { AnswerErrors, BookingAnswers } from "./bookingAnswers.ts";
import { FocusNote } from "./FocusNote.tsx";

const NOTE_ROWS = 4;

interface ContactStepProps {
  answers: BookingAnswers;
  errors: AnswerErrors;
  onChange: (patch: Partial<BookingAnswers>) => void;
  /** The client whose link this is; undefined for anyone the studio does not know. */
  client: Visitor | undefined;
  onNotMe: () => void;
  isLinkGone: boolean;
  /** Whose numbers need no code; undefined when every number does. */
  phoneCountry: PhoneCountry | undefined;
}

/** As a `ref`: the field takes the focus of the button it replaced. */
function takeFocus(element: HTMLInputElement | null): void {
  element?.focus();
}

/** The `onChange` of the field `field`, the same from one render to the next. */
function useField(onChange: ContactStepProps["onChange"], field: keyof BookingAnswers): (text: string) => void {
  return useCallback(
    (text: string) => {
      onChange({ [field]: text });
    },
    [field, onChange],
  );
}

/** As the intake asks, but that an email alone will do: the link and the answer go there. */
function ContactFields({
  answers,
  errors,
  onChange,
  phoneCountry,
  takesFocus,
}: Pick<ContactStepProps, "answers" | "errors" | "onChange" | "phoneCountry"> & { takesFocus: boolean }): ReactElement {
  const changeName = useField(onChange, "name");
  const changePhone = useField(onChange, "phone");
  const changeInstagram = useField(onChange, "instagram");
  const changeEmail = useField(onChange, "email");
  return (
    <>
      <TextField
        label={m.intake_name_label()}
        name="name"
        autoComplete="name"
        value={answers.name}
        onChange={changeName}
        error={errors.name}
        inputRef={takesFocus ? takeFocus : undefined}
      />
      <p className="text-base text-muted-foreground">{m.book_reach_hint()}</p>
      <TextField
        label={m.intake_phone_label()}
        name="phone"
        type="tel"
        inputMode="tel"
        autoComplete="tel"
        value={answers.phone}
        onChange={changePhone}
        error={errors.phone}
        description={
          phoneCountry === undefined
            ? m.intake_phone_hint()
            : m.intake_phone_hint_other({ prefix: phoneCountry.prefix })
        }
      />
      <HandleField
        label={m.intake_instagram_label()}
        name="instagram"
        value={answers.instagram}
        onChange={changeInstagram}
        error={errors.instagram}
      />
      <TextField
        label={m.book_email_label()}
        name="email"
        type="email"
        inputMode="email"
        autoComplete="email"
        value={answers.email}
        onChange={changeEmail}
        error={errors.email}
        description={m.book_email_hint()}
      />
    </>
  );
}

function helloTo({ firstName }: Visitor): string {
  return firstName === undefined ? m.intake_known_hello_nameless() : m.intake_known_hello({ name: firstName });
}

/** Who asks, unless the studio knows, and a note for it. */
function ContactStep(props: ContactStepProps): ReactElement {
  const { answers, errors, onChange, client, onNotMe, isLinkGone, phoneCountry } = props;
  const [saidNotMe, setSaidNotMe] = useState(false);
  const notMe = useCallback(() => {
    setSaidNotMe(true);
    onNotMe();
  }, [onNotMe]);
  const changeNote = useField(onChange, "note");
  return (
    <section aria-labelledby="book-contact" className="flex flex-col gap-6">
      <h2 id="book-contact" className="text-xl font-semibold">
        {client === undefined ? m.book_contact_title() : helloTo(client)}
      </h2>
      {isLinkGone ? <FocusNote>{m.intake_known_gone()}</FocusNote> : undefined}
      {client === undefined ? (
        <ContactFields
          answers={answers}
          errors={errors}
          onChange={onChange}
          phoneCountry={phoneCountry}
          takesFocus={saidNotMe}
        />
      ) : (
        <KnownClient client={client} onNotMe={notMe} />
      )}
      <TextArea
        label={m.book_note_label()}
        name="note"
        rows={NOTE_ROWS}
        value={answers.note}
        onChange={changeNote}
        error={errors.note}
        description={m.book_note_hint()}
      />
    </section>
  );
}

export { ContactStep };
