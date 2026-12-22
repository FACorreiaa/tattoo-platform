import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import type { Weekday } from "@/features/intake/answers.ts";
import { weekdayOptions } from "@/features/intake/labels.ts";
import type { StepProps } from "@/features/intake/stepProps.ts";
import type { Visitor } from "@/features/visitor/useVisitor.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ChipSet } from "@/ui/ChipGroup.tsx";
import { HandleField } from "@/ui/HandleField.tsx";
import { TextField } from "@/ui/TextField.tsx";

/** Who receives what the visitor leaves here, and what for. */
function ContactNotice({ studioName }: { studioName: string }): ReactElement {
  return <p className="text-base">{m.intake_contact_notice({ studio: studioName })}</p>;
}

/** A client the studio knows: no contact details to ask for, and a way out for anyone else on their link. */
function KnownClient({ client, onNotMe }: { client: Visitor; onNotMe: () => void }): ReactElement {
  const { firstName } = client;
  return (
    <div className="flex flex-col items-start gap-4">
      <p className="text-base">{m.intake_known_body()}</p>
      <Button onPress={onNotMe}>
        {firstName === undefined ? m.intake_known_not_me_nameless() : m.intake_known_not_me({ name: firstName })}
      </Button>
    </div>
  );
}

/** How the studio answers: a name and WhatsApp or Instagram. */
function ContactFields({
  answers,
  errors,
  onChange,
}: Pick<StepProps, "answers" | "errors" | "onChange">): ReactElement {
  const changeName = useCallback(
    (name: string) => {
      onChange({ name });
    },
    [onChange],
  );
  const changePhone = useCallback(
    (phone: string) => {
      onChange({ phone });
    },
    [onChange],
  );
  const changeInstagram = useCallback(
    (instagram: string) => {
      onChange({ instagram });
    },
    [onChange],
  );
  const changeEmail = useCallback(
    (email: string) => {
      onChange({ email });
    },
    [onChange],
  );
  return (
    <>
      <TextField
        label={m.intake_name_label()}
        name="name"
        autoComplete="name"
        value={answers.name}
        onChange={changeName}
        error={errors.name}
      />
      <TextField
        label={m.intake_phone_label()}
        name="phone"
        type="tel"
        inputMode="tel"
        autoComplete="tel"
        value={answers.phone}
        onChange={changePhone}
        error={errors.phone}
        description={m.intake_phone_hint()}
      />
      <HandleField
        label={m.intake_instagram_label()}
        name="instagram"
        value={answers.instagram}
        onChange={changeInstagram}
        error={errors.instagram}
        description={m.intake_instagram_hint()}
      />
      <TextField
        label={m.intake_email_label()}
        name="email"
        type="email"
        inputMode="email"
        autoComplete="email"
        value={answers.email}
        onChange={changeEmail}
        error={errors.email}
      />
    </>
  );
}

/** How to reach the visitor, unless the studio already knows, and when they are free. */
function ContactStep({ intake, answers, errors, onChange, client }: StepProps): ReactElement {
  const days = useMemo(() => weekdayOptions(), []);
  const notMe = useCallback(() => {
    onChange({ notKnown: true });
  }, [onChange]);
  const changeDays = useCallback(
    (preferredDays: readonly Weekday[]) => {
      onChange({ preferredDays });
    },
    [onChange],
  );
  const changeNote = useCallback(
    (availabilityNote: string) => {
      onChange({ availabilityNote });
    },
    [onChange],
  );
  return (
    <>
      <ContactNotice studioName={intake.studioName} />
      {client === undefined ? (
        <ContactFields answers={answers} errors={errors} onChange={onChange} />
      ) : (
        <KnownClient client={client} onNotMe={notMe} />
      )}
      <ChipSet label={m.intake_days_label()} values={answers.preferredDays} onChange={changeDays} options={days} />
      <TextField
        label={m.intake_note_label()}
        name="availability"
        autoComplete="off"
        value={answers.availabilityNote}
        onChange={changeNote}
        error={errors.availabilityNote}
      />
    </>
  );
}

export { ContactStep };
