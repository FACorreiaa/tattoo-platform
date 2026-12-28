import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";

type FormDetails = components["schemas"]["FormDetails"];
type PublicForm = components["schemas"]["PublicForm"];
type PublicFormInput = components["schemas"]["PublicFormInput"];

const SERVER_ERROR = 500;
const GIVE_UP_MS = 60_000;

/** `refused` has the API's code. `unknown`: nobody can say whether the studio has it. */
type FormAnswer = { kind: "stored" } | { kind: "refused"; code: string } | { kind: "unknown" };

/** `GET /public/studios/{slug}/bookings/{token}/form`; undefined when it could not be read. */
async function getForm(slug: string, token: string): Promise<PublicForm | undefined> {
  try {
    const { data } = await apiClient.GET("/public/studios/{slug}/bookings/{token}/form", {
      params: { path: { slug, token } },
      signal: AbortSignal.timeout(GIVE_UP_MS),
    });
    return data;
  } catch {
    return undefined;
  }
}

/** `PUT /public/studios/{slug}/bookings/{token}/form`. It takes the place of the one before, so it can be sent again. */
async function sendForm(slug: string, token: string, body: PublicFormInput): Promise<FormAnswer> {
  try {
    const { data, error, response } = await apiClient.PUT("/public/studios/{slug}/bookings/{token}/form", {
      params: { path: { slug, token } },
      body,
      signal: AbortSignal.timeout(GIVE_UP_MS),
    });
    if (data !== undefined) {
      return { kind: "stored" };
    }
    return response.status >= SERVER_ERROR || error?.code === undefined
      ? { kind: "unknown" }
      : { kind: "refused", code: error.code };
  } catch {
    return { kind: "unknown" };
  }
}

export type { FormAnswer, FormDetails, PublicForm, PublicFormInput };
export { getForm, sendForm };
