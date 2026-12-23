import { useQuery, useQueryClient } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useState } from "react";

import { LoadState } from "@/features/campaigns/LoadState.tsx";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import { ServiceForm } from "./ServiceForm.tsx";
import type { Service } from "./serviceQueries.ts";
import { servicesQuery } from "./serviceQueries.ts";
import { ServiceRow } from "./ServiceRow.tsx";
import { ADD_BUTTON_ID, NEW, SERVICES_HEADING_ID, useOpenService } from "./useOpenService.ts";

/** Puts a service as the API stored it in the list, last when it is new, and then reads the list again. */
function useKeepService(studioSlug: string): (stored: Service) => void {
  const queryClient = useQueryClient();
  return useCallback(
    (stored: Service) => {
      const { queryKey } = servicesQuery(studioSlug);
      queryClient.setQueryData(queryKey, (services = []) =>
        services.some(({ id }) => id === stored.id)
          ? services.map((service) => (service.id === stored.id ? stored : service))
          : [...services, stored],
      );
      void queryClient.invalidateQueries({ queryKey });
    },
    [queryClient, studioSlug],
  );
}

function emptyText(canEdit: boolean): string {
  return canEdit ? m.services_empty() : m.services_empty_read_only();
}

/** The archived services, kept because sessions name them. */
function ArchivedServices({ services }: { services: readonly Service[] }): ReactElement | undefined {
  const archived = services.filter((service) => service.archived);
  if (archived.length === 0) {
    return undefined;
  }
  return (
    <section aria-labelledby="services-archived" className="flex flex-col gap-4">
      <h2 id="services-archived" className="text-xl font-semibold">
        {m.services_archived_title()}
      </h2>
      <ul className="flex flex-col border-t border-border">
        {archived.map((service) => (
          <ServiceRow key={service.id} service={service} />
        ))}
      </ul>
    </section>
  );
}

interface ServiceListProps {
  studioSlug: string;
  canEdit: boolean;
}

/** The services in order, each edited in its own place, the button that adds one, and the archived ones apart. */
function ServiceList({ studioSlug, canEdit }: ServiceListProps): ReactElement {
  const services = useQuery(servicesQuery(studioSlug));
  const keep = useKeepService(studioSlug);
  const { open: opened, show, close } = useOpenService();
  const [savedName, setSavedName] = useState<string>();
  const edit = useCallback(
    (service: string) => {
      setSavedName(undefined);
      show(service);
    },
    [show],
  );
  const add = useCallback(() => {
    edit(NEW);
  }, [edit]);
  const cancel = useCallback(() => {
    close();
  }, [close]);
  const finish = useCallback(
    (stored: Service) => {
      keep(stored);
      setSavedName(stored.archived ? undefined : stored.name);
      close(stored.archived ? SERVICES_HEADING_ID : undefined);
    },
    [close, keep],
  );
  if (services.data === undefined) {
    return <LoadState isPending={services.isPending} error={services.error} failed={m.services_failed} />;
  }
  const active = services.data.filter(({ archived }) => !archived);
  // A service archived in another tab has no row left to hold its form, so the form is closed.
  const open = opened === NEW || active.some(({ id }) => id === opened) ? opened : undefined;
  return (
    <div className="flex max-w-(--container-prose) flex-col gap-12">
      <div className="flex flex-col gap-6">
        {active.length === 0 && open === undefined ? (
          <p className="text-base text-muted-foreground">{emptyText(canEdit)}</p>
        ) : undefined}
        {active.length === 0 ? undefined : (
          <ul aria-labelledby={SERVICES_HEADING_ID} className="flex flex-col border-t border-border">
            {active.map((service) =>
              service.id === open ? (
                <li key={service.id} className="border-b border-border py-6">
                  <ServiceForm service={service} onDone={finish} onCancel={cancel} />
                </li>
              ) : (
                <ServiceRow
                  key={service.id}
                  service={service}
                  onEdit={canEdit ? edit : undefined}
                  isLocked={open !== undefined}
                />
              ),
            )}
          </ul>
        )}
        {open === NEW ? <ServiceForm onDone={finish} onCancel={cancel} /> : undefined}
        {canEdit && open === undefined ? (
          <Button id={ADD_BUTTON_ID} variant="primary" className="self-start" onPress={add}>
            {m.services_add()}
          </Button>
        ) : undefined}
        {savedName === undefined ? undefined : (
          <output className="text-base wrap-anywhere text-foreground">{m.services_saved({ name: savedName })}</output>
        )}
      </div>
      <ArchivedServices services={services.data} />
    </div>
  );
}

export { ServiceList };
