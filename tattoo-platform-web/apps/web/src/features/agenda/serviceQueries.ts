import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, retryOnlyFailures } from "@/lib/apiFailure.ts";

type Service = components["schemas"]["AgendaService"];
type ServiceInput = components["schemas"]["AgendaServiceInput"];

async function fetchServices(): Promise<Service[]> {
  const { data, error, response } = await apiClient.GET("/agenda/services");
  if (data === undefined) {
    throw new ApiFailureError("GET /agenda/services", response, error);
  }
  return data.items;
}

/** Every service of the studio in its order, the archived ones last. Staff only. */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function servicesQuery(studioSlug: string) {
  return queryOptions({
    queryKey: ["agenda-services", studioSlug],
    queryFn: fetchServices,
    retry: retryOnlyFailures,
  });
}

/** Adds a service, or replaces every field of `serviceId` when it is given. */
async function saveService(input: ServiceInput, serviceId?: string): Promise<Service> {
  const { data, error, response } =
    serviceId === undefined
      ? await apiClient.POST("/agenda/services", { body: input })
      : await apiClient.PUT("/agenda/services/{serviceId}", { params: { path: { serviceId } }, body: input });
  if (data === undefined) {
    throw new ApiFailureError("saving a service", response, error);
  }
  return data;
}

/** Archives a service for good: the API has no way back. */
async function archiveService(serviceId: string): Promise<Service> {
  const { data, error, response } = await apiClient.POST("/agenda/services/{serviceId}/archive", {
    params: { path: { serviceId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /agenda/services/{serviceId}/archive", response, error);
  }
  return data;
}

export type { Service, ServiceInput };
export { fetchServices, archiveService, saveService, servicesQuery };
