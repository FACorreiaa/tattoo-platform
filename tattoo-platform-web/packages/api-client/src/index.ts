import type { Client } from "openapi-fetch";
import createClient from "openapi-fetch";

import type { components, paths } from "./schema.gen.ts";

type ApiClient = Client<paths>;
/** Every error body: `{ code, message }`. Switch on `code`, never on `message`. */
type ApiError = components["schemas"]["Error"];

/**
 * A typed client for the Tattoo Platform API. In the browser `baseUrl` is `/api`: the dev server and
 * the production origin both route it to the API, so the `tp_session` cookie is first-party and
 * `credentials: "include"` sends it.
 */
function createApiClient(baseUrl = "/api"): ApiClient {
  return createClient<paths>({ baseUrl, credentials: "include" });
}

export type { ApiClient, ApiError, components, paths };
export { createApiClient };
