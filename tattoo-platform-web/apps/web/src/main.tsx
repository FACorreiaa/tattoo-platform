import { RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";

import { syncDocumentLanguage } from "./features/i18n/locale.ts";
import { LocaleBoundary } from "./features/i18n/LocaleBoundary.tsx";
import { startColorMode } from "./features/theme/colorMode.ts";
import { createAppRouter } from "./router.tsx";

import "./styles/app.css";

// No QueryClient here: TanStack Query belongs to the console and loads with the lazy `/app` chunk, so
// public pages (login, the studio page) do not ship it.
const router = createAppRouter();

syncDocumentLanguage();
startColorMode();

const root = document.querySelector("#root");
if (root === null) {
  throw new Error("#root missing from index.html");
}
createRoot(root).render(
  <StrictMode>
    <LocaleBoundary>
      <RouterProvider router={router} />
    </LocaleBoundary>
  </StrictMode>,
);
