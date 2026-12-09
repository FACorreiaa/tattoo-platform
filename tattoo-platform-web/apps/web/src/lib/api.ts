import { createApiClient } from "@tp/api-client";

/** The app's one API client: same-origin `/api`, cookies included. */
const api = createApiClient();

export { api };
