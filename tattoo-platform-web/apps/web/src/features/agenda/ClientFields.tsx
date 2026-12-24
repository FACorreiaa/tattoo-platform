import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import type { Client } from "@/features/clients/clientQueries.ts";
import { atHandle } from "@/features/clients/clientQueries.ts";
import { MAX_OPTIONS, useClientSearch } from "@/features/clients/useClientSearch.ts";
import type { PhoneCountry } from "@/features/intake/contact.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { Combobox } from "@/ui/Combobox.tsx";

import type { BookDraft, BookErrors } from "./bookDraft.ts";
import { ContactFields } from "./ContactFields.tsx";
import type { ChangeField } from "./useDraftForm.ts";

interface ClientFieldsProps {
  studioSlug: string;
  draft: BookDraft;
  change: ChangeField<BookDraft>;
  patch: (fields: Partial<BookDraft>) => void;
  errors: BookErrors;
  phoneCountry: PhoneCountry | undefined;
}

interface ClientOption {
  id: string;
  /** What the list shows. */
  name: string;
  client: NonNullable<BookDraft["client"]>;
}

/** The name and one contact: two clients can have the same name. */
function optionOf({ id, name, email, phone, instagramHandle }: Client): ClientOption {
  const contact = email ?? phone ?? (instagramHandle === undefined ? undefined : atHandle(instagramHandle));
  const client = { id, name, hasEmail: email !== undefined };
  return { id, name: contact === undefined ? name : `${name} · ${contact}`, client };
}

/** The studio's clients, searched as their name is typed. Typing on forgets the one picked. */
function ClientPicker({
  studioSlug,
  draft,
  patch,
  errors,
}: Omit<ClientFieldsProps, "change" | "phoneCountry">): ReactElement {
  const found = useClientSearch(studioSlug, draft.clientText, draft.client?.name);
  const options = useMemo(() => found.slice(0, MAX_OPTIONS).map((client) => optionOf(client)), [found]);
  const type = useCallback(
    (clientText: string) => {
      patch({ clientText, client: undefined });
    },
    [patch],
  );
  const pick = useCallback(
    ({ client }: ClientOption) => {
      patch({ client, clientText: client.name });
    },
    [patch],
  );
  return (
    <Combobox
      label={m.session_client_label()}
      description={m.client_referrer_description()}
      inputValue={draft.clientText}
      onInputChange={type}
      options={options}
      onSelect={pick}
      emptyText={m.client_referrer_none()}
      error={errors.client}
    />
  );
}

/** Who the session is for: a client of the studio, or someone new. */
function ClientFields({ studioSlug, draft, change, patch, errors, phoneCountry }: ClientFieldsProps): ReactElement {
  const { client, clientText, isNewContact, name } = draft;
  const toggle = useCallback(() => {
    // Someone who was searched for and is not there is who they are about to write.
    const isWritten = !isNewContact && client === undefined && name === "";
    patch({ isNewContact: !isNewContact, ...(isWritten ? { name: clientText.trim() } : {}) });
  }, [patch, client, clientText, isNewContact, name]);
  return (
    <div className="flex flex-col gap-4">
      {isNewContact ? (
        <ContactFields draft={draft} change={change} errors={errors} phoneCountry={phoneCountry} />
      ) : (
        <ClientPicker studioSlug={studioSlug} draft={draft} patch={patch} errors={errors} />
      )}
      <Button variant="ghost" className="self-start" onPress={toggle}>
        {isNewContact ? m.session_contact_pick() : m.session_contact_new()}
      </Button>
    </div>
  );
}

export type { ClientFieldsProps };
export { ClientFields };
