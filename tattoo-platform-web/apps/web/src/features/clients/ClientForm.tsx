import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { ReactElement, RefObject, SubmitEvent } from "react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { Select } from "@/ui/Select.tsx";
import { TextField } from "@/ui/TextField.tsx";

import type { Errors, Field, TextFieldName, ValueName, Values } from "./clientFormValues.ts";
import { fieldOptions, filled, placeFailure, startingValues, toInput } from "./clientFormValues.ts";
import type { Client, ClientDetail, ClientInput, ClientRef } from "./clientQueries.ts";
import { clientsKey, isSessionLost, saveClient } from "./clientQueries.ts";
import { ReferrerField } from "./ReferrerField.tsx";

type Inputs = Readonly<Record<TextFieldName, RefObject<HTMLInputElement | null>>>;

const TEXT_FIELDS: ReadonlySet<Field> = new Set(["name", "email", "phone", "instagram"]);

function isTextField(field: Field): field is TextFieldName {
  return TEXT_FIELDS.has(field);
}

interface ClientFormProps {
  /** For the "referred by" search, which shares the list's cache. */
  studioSlug: string;
  /** The client to edit; without one the form creates a client. */
  client?: ClientDetail | undefined;
  onSaved: (client: Client) => void;
  /** Shown as a ghost button next to save when given. */
  onCancel?: (() => void) | undefined;
  /** Called when the session or its studio went away mid-visit, so the console can recheck. */
  onSessionLost?: (() => void) | undefined;
  /** Focus the name field when the form opens in place of something focused (the detail page's "Editar"). */
  focusOnOpen?: boolean | undefined;
}

interface FormState {
  values: Values;
  errors: Errors;
  problem: string | undefined;
  pending: boolean;
  inputs: Inputs;
  update: (field: ValueName, value: string) => void;
  handleReferrer: (referrer: ClientRef | undefined) => void;
  handleSubmit: (event: SubmitEvent<HTMLFormElement>) => void;
}

/** The save itself: on a refusal, the message goes on the field it names or above the buttons. */
function useSave(
  { studioSlug, client, onSaved, onSessionLost }: ClientFormProps,
  show: (errors: Errors, problem: string | undefined, field?: Field) => void,
): { save: (input: ClientInput) => void; pending: boolean } {
  const queryClient = useQueryClient();
  const mutation = useMutation({
    mutationFn: (input: ClientInput) => saveClient(input, client?.id),
    onSuccess: (saved) => {
      // The list, every search and this client's page show what was saved.
      void queryClient.invalidateQueries({ queryKey: clientsKey(studioSlug) });
      onSaved(saved);
    },
    onError: (error) => {
      if (isSessionLost(error)) {
        onSessionLost?.();
      }
      const { field, message } = placeFailure(error);
      if (field === undefined || message === undefined) {
        show({}, message);
      } else {
        show({ [field]: message }, undefined, field);
      }
    },
  });
  const { mutate } = mutation;
  const save = useCallback(
    (input: ClientInput) => {
      mutate(input);
    },
    [mutate],
  );
  return { save, pending: mutation.isPending };
}

/** Moves focus to `input` once, when the form opens, if asked to. */
function useFocusOnOpen(input: RefObject<HTMLInputElement | null>, focusOnOpen: boolean | undefined): void {
  useEffect(() => {
    if (focusOnOpen === true) {
      input.current?.focus();
    }
  }, [input, focusOnOpen]);
}

function useClientForm(props: ClientFormProps): FormState {
  const [values, setValues] = useState(() => startingValues(props.client));
  const [errors, setErrors] = useState<Errors>({});
  const [problem, setProblem] = useState<string | undefined>(undefined);
  const nameInput = useRef<HTMLInputElement>(null);
  const emailInput = useRef<HTMLInputElement>(null);
  const phoneInput = useRef<HTMLInputElement>(null);
  const instagramInput = useRef<HTMLInputElement>(null);
  const inputs: Inputs = useMemo(
    () => ({ name: nameInput, email: emailInput, phone: phoneInput, instagram: instagramInput }),
    [],
  );
  /** Shows the errors and moves focus to the field that has one, so a screen reader hears it at once. */
  const show = useCallback(
    (next: Errors, message: string | undefined, field?: Field) => {
      setErrors(next);
      setProblem(message);
      if (field !== undefined && isTextField(field)) {
        inputs[field].current?.focus();
      }
    },
    [inputs],
  );
  const { save, pending } = useSave(props, show);
  useFocusOnOpen(nameInput, props.focusOnOpen);
  const update = useCallback((field: ValueName, value: string) => {
    setValues((current) => ({ ...current, [field]: value }));
    setErrors((current) => ({ ...current, [field]: undefined }));
  }, []);
  const handleReferrer = useCallback((referrer: ClientRef | undefined) => {
    setValues((current) => ({ ...current, referrer }));
    setErrors((current) => ({ ...current, referredBy: undefined }));
  }, []);
  const handleSubmit = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      if (filled(values.name)) {
        show({}, undefined);
        save(toInput(values));
      } else {
        show({ name: m.client_name_required() }, undefined, "name");
      }
    },
    [save, show, values],
  );
  return { values, errors, problem, pending, inputs, update, handleReferrer, handleSubmit };
}

/** One setter per field, so each input gets a stable `onChange`. */
function useSetter(form: FormState, field: ValueName): (value: string) => void {
  const { update } = form;
  return useCallback(
    (value: string) => {
      update(field, value);
    },
    [update, field],
  );
}

function ContactFields({ form }: { form: FormState }): ReactElement {
  const { values, errors, inputs } = form;
  return (
    <>
      <TextField
        label={m.client_name_label()}
        name="name"
        autoComplete="off"
        isRequired
        validationBehavior="aria"
        value={values.name}
        onChange={useSetter(form, "name")}
        error={errors.name}
        inputRef={inputs.name}
      />
      <TextField
        label={m.client_email_label()}
        name="email"
        type="email"
        autoComplete="off"
        validationBehavior="aria"
        value={values.email}
        onChange={useSetter(form, "email")}
        error={errors.email}
        inputRef={inputs.email}
      />
      <TextField
        label={m.client_phone_label()}
        name="phone"
        type="tel"
        autoComplete="off"
        description={m.client_phone_description()}
        value={values.phone}
        onChange={useSetter(form, "phone")}
        error={errors.phone}
        inputRef={inputs.phone}
      />
      <TextField
        label={m.client_instagram_label()}
        name="instagram"
        autoComplete="off"
        description={m.client_instagram_description()}
        value={values.instagram}
        onChange={useSetter(form, "instagram")}
        error={errors.instagram}
        inputRef={inputs.instagram}
      />
    </>
  );
}

interface ProfileProps {
  form: FormState;
  studioSlug: string;
  clientId: string | undefined;
}

function ProfileFields({ form, studioSlug, clientId }: ProfileProps): ReactElement {
  const { values, errors, handleReferrer } = form;
  const { locales, sources } = useMemo(() => fieldOptions(), []);
  return (
    <>
      <Select
        label={m.client_locale_label()}
        name="locale"
        value={values.locale}
        onChange={useSetter(form, "locale")}
        options={locales}
        error={errors.locale}
      />
      <Select
        label={m.client_source_label()}
        name="source"
        value={values.source}
        onChange={useSetter(form, "source")}
        options={sources}
        error={errors.source}
      />
      <ReferrerField
        studioSlug={studioSlug}
        value={values.referrer}
        onChange={handleReferrer}
        excludeId={clientId}
        error={errors.referredBy}
      />
    </>
  );
}

/**
 * The client's details, to create a client or to edit one. Only the name is required. What is typed is
 * sent as typed and the server normalises it; its refusals land on the field they name (an invalid
 * phone, a taken email), and anything else is said above the buttons.
 */
function ClientForm(props: ClientFormProps): ReactElement {
  const { studioSlug, client, onCancel } = props;
  const form = useClientForm(props);
  const { handleSubmit, problem, pending } = form;
  return (
    <form noValidate className="flex max-w-(--container-prose) flex-col gap-6" onSubmit={handleSubmit}>
      <ContactFields form={form} />
      <ProfileFields form={form} studioSlug={studioSlug} clientId={client?.id} />
      {problem === undefined ? undefined : <ErrorNote>{problem}</ErrorNote>}
      <div className="flex flex-wrap gap-3">
        <Button type="submit" variant="primary" isPending={pending}>
          {client === undefined ? m.client_create() : m.client_save()}
        </Button>
        {onCancel === undefined ? undefined : (
          <Button variant="ghost" onPress={onCancel}>
            {m.common_cancel()}
          </Button>
        )}
      </div>
    </form>
  );
}

export type { ClientFormProps };
export { ClientForm };
