import type { Client } from "openapi-fetch";
import createClient from "openapi-fetch";

import type { components, paths } from "./schema.gen.ts";

type ApiClient = Client<paths>;
/** Every error body: `{ code, message }`. Switch on `code`, never on `message`. */
type ApiError = components["schemas"]["Error"];

/** openapi-fetch keeps the `fetch` it was given at creation; this one looks up the global on each call. */
function globalFetch(request: Request): Promise<Response> {
  return globalThis.fetch(request);
}

/**
 * A typed client for the Tattoo Platform API. In the browser `baseUrl` is `/api`: the dev server and
 * the production origin both route it to the API, so the `tp_session` cookie is first-party and
 * `credentials: "include"` sends it. A client made once at module scope still uses whatever `fetch`
 * is global when it is called, so tests can stub it.
 */
function createApiClient(baseUrl = "/api"): ApiClient {
  return createClient<paths>({ baseUrl, credentials: "include", fetch: globalFetch });
}

export type { ApiClient, ApiError, components, paths };
export { createApiClient };
