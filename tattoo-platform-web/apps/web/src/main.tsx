import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";

import { createAppRouter } from "./router.tsx";

import "./styles/app.css";

const queryClient = new QueryClient();
const router = createAppRouter(queryClient);

const root = document.querySelector("#root");
if (root === null) {
  throw new Error("#root missing from index.html");
}
createRoot(root).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
);
