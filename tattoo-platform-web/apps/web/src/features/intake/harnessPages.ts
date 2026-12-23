import { apiClient } from "@/lib/api.ts";
import type { Pages } from "@/testing/renderRoutes.tsx";

import { HarnessPage } from "./HarnessPage.tsx";

const PATH = "/demo/intake";
const STUDIO = "/demo";
const STUDIO_TEXT = "studio";

function Studio(): string {
  return STUDIO_TEXT;
}

/** The form, and the studio's page behind it: like the real one, that waits for its data before it shows. */
const PAGES: Pages = {
  [PATH]: HarnessPage,
  [STUDIO]: {
    component: Studio,
    loader: () => apiClient.GET("/public/studios/{slug}", { params: { path: { slug: "demo" } } }),
  },
};

export { loadSendIntake } from "./loadSendIntake.ts";
export { PAGES, PATH, STUDIO, STUDIO_TEXT };
