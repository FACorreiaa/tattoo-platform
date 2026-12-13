import { createApiClient } from "@tp/api-client";

const STUDIO_HEADER = "X-Tp-Tenant";
const CONFLICT = 409;

let activeTenantId = undefined as string | undefined;
const studioChangedListeners = new Set<() => void>();

/**
 * Records which studio this tab is showing. The session code calls it each time `/me` loads, so every
 * request after carries the id of the studio the page was rendered for, not whatever another tab chose.
 */
function setActiveTenantId(id: string | undefined): void {
  activeTenantId = id;
}

/** True for the API's 409 `studio_changed` body: the session's active studio is no longer this tab's. */
function isStudioChanged(error: unknown): boolean {
  return typeof error === "object" && error !== null && "code" in error && error.code === "studio_changed";
}

/** Calls `listener` whenever a request is answered 409 `studio_changed`. Returns the way to stop. */
function onStudioChanged(listener: () => void): () => void {
  studioChangedListeners.add(listener);
  return () => {
    studioChangedListeners.delete(listener);
  };
}

/**
 * The app's one API client: same-origin `/api`, cookies included, and `X-Tp-Tenant` on every request
 * so the server can refuse a write from a tab whose studio was switched elsewhere.
 */
const apiClient = createApiClient();
apiClient.use({
  onRequest({ request }) {
    if (activeTenantId !== undefined) {
      request.headers.set(STUDIO_HEADER, activeTenantId);
    }
    return request;
  },
  async onResponse({ response }) {
    if (response.status === CONFLICT) {
      const body: unknown = await response
        .clone()
        .json()
        .catch(() => undefined);
      if (isStudioChanged(body)) {
        for (const listener of studioChangedListeners) {
          listener();
        }
      }
    }
    return response;
  },
});

export { apiClient, isStudioChanged, onStudioChanged, setActiveTenantId };
