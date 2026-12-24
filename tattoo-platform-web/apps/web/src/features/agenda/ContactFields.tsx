import type { ReactElement } from "react";

import type { PhoneCountry } from "@/features/intake/contact.ts";
import { m } from "@/paraglide/messages.js";
import { TextField } from "@/ui/TextField.tsx";

import type { BookDraft, BookErrors } from "./bookDraft.ts";
import type { ChangeField } from "./useDraftForm.ts";
import { useSetField } from "./useDraftForm.ts";

interface ContactFieldsProps {
  draft: BookDraft;
  change: ChangeField<BookDraft>;
  errors: BookErrors;
  /** Whose numbers need no code; undefined when every number does. */
  phoneCountry: PhoneCountry | undefined;
}

const HINT_ID = "session-contact-hint";

/** Someone who may not be a client yet: a name and one way to reach them. */
function ContactFields({ draft, change, errors, phoneCountry }: ContactFieldsProps): ReactElement {
  const setName = useSetField(change, "name");
  const setPhone = useSetField(change, "phone");
  const setEmail = useSetField(change, "email");
  const setInstagram = useSetField(change, "instagram");
  return (
    <fieldset aria-describedby={HINT_ID} className="flex flex-col gap-6">
      <legend className="mb-2 text-xl font-semibold">{m.session_contact_title()}</legend>
      <p id={HINT_ID} className="text-base text-muted-foreground">
        {m.session_contact_hint()}
      </p>
      <TextField
        label={m.client_name_label()}
        autoComplete="off"
        value={draft.name}
        onChange={setName}
        error={errors.name}
      />
      <TextField
        label={m.client_phone_label()}
        type="tel"
        autoComplete="off"
        value={draft.phone}
        onChange={setPhone}
        error={errors.phone}
        description={
          phoneCountry === undefined
            ? m.intake_phone_hint()
            : m.intake_phone_hint_other({ prefix: phoneCountry.prefix })
        }
      />
      <TextField
        label={m.client_email_label()}
        inputMode="email"
        autoComplete="off"
        value={draft.email}
        onChange={setEmail}
        error={errors.email}
      />
      <TextField
        label={m.client_instagram_label()}
        autoComplete="off"
        value={draft.instagram}
        onChange={setInstagram}
        error={errors.instagram}
      />
    </fieldset>
  );
}

export { ContactFields };
