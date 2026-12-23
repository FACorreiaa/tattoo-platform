import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";

type Visitor = components["schemas"]["Visitor"];

const UNKNOWN: Visitor = { known: false, consent: "unasked" };

/**
 * `GET /public/studios/{slug}/visitor`: whom the `tp_c` cookie stands for at this studio. Anything that
 * goes wrong is an unknown visitor: the page works the same without it.
 */
async function getVisitor(slug: string, signal?: AbortSignal): Promise<Visitor> {
  try {
    const { data } = await apiClient.GET("/public/studios/{slug}/visitor", {
      params: { path: { slug } },
      ...(signal === undefined ? {} : { signal }),
    });
    return data ?? UNKNOWN;
  } catch {
    return UNKNOWN;
  }
}

export type { Visitor };
export { getVisitor, UNKNOWN };
