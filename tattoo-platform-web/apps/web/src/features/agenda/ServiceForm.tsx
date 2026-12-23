import type { ReactElement, SubmitEvent } from "react";
import { useCallback, useEffect, useMemo, useRef } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { ArchiveService } from "./ArchiveService.tsx";
import { ServiceFields } from "./ServiceFields.tsx";
import type { ServiceDraft, ServiceErrors } from "./serviceForm.ts";
import { checkService, draftOfService, NEW_SERVICE, serviceErrorsOf } from "./serviceForm.ts";
import type { Service, ServiceInput } from "./serviceQueries.ts";
import { saveService } from "./serviceQueries.ts";
import { useDraftForm } from "./useDraftForm.ts";

interface ServiceFormProps {
  /** The service to edit; without it the form adds one. */
  service?: Service | undefined;
  /** With the service as the API stored it, or archived it. */
  onDone: (stored: Service) => void;
  onCancel: () => void;
}

/** Adds or edits a service, in the page. An edit can also archive it, after asking. */
function ServiceForm({ service, onDone, onCancel }: ServiceFormProps): ReactElement {
  const start = useMemo(() => (service === undefined ? NEW_SERVICE : draftOfService(service)), [service]);
  const form = useDraftForm<ServiceDraft, ServiceErrors, ServiceInput, Service>({
    start,
    check: checkService,
    send: (input) => saveService(input, service?.id),
    refused: serviceErrorsOf,
    onSaved: (stored) => {
      onDone(stored);
      return draftOfService(stored);
    },
    failed: () => m.services_save_failed(),
  });
  const { draft, change, errors, formError, isPending, submit, fieldsRef } = form;
  const nameRef = useRef<HTMLInputElement>(null);
  useEffect(() => {
    nameRef.current?.focus();
  }, []);
  const send = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      submit();
    },
    [submit],
  );
  const title = service === undefined ? m.services_add() : m.services_edit_named({ name: service.name });
  return (
    <form noValidate aria-label={title} onSubmit={send} className="flex flex-col gap-6">
      <h2 className="text-xl font-semibold wrap-anywhere">{title}</h2>
      <div ref={fieldsRef}>
        <ServiceFields draft={draft} errors={errors} onChange={change} nameRef={nameRef} />
      </div>
      {formError === undefined ? undefined : <ErrorNote>{formError}</ErrorNote>}
      <div className="flex flex-wrap items-center gap-3">
        <Button type="submit" variant="primary" isPending={isPending}>
          {m.services_save()}
        </Button>
        <Button onPress={onCancel}>{m.common_cancel()}</Button>
        {service === undefined ? undefined : <ArchiveService service={service} onArchived={onDone} />}
      </div>
    </form>
  );
}

export { ServiceForm };
