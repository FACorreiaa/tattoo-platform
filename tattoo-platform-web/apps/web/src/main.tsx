import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";

import { syncDocumentLanguage } from "./features/i18n/locale.ts";
import { LocaleBoundary } from "./features/i18n/LocaleBoundary.tsx";
import { createAppRouter } from "./router.tsx";

import "./styles/app.css";

const queryClient = new QueryClient();
const router = createAppRouter(queryClient);

syncDocumentLanguage();

const root = document.querySelector("#root");
if (root === null) {
  throw new Error("#root missing from index.html");
}
createRoot(root).render(
  <StrictMode>
    <LocaleBoundary>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </LocaleBoundary>
  </StrictMode>,
);
