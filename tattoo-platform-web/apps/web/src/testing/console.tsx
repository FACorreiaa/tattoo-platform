import type { RouteComponent } from "@tanstack/react-router";
import { cleanup } from "@testing-library/react";
import { vi } from "vite-plus/test";

import { ConsoleLayout } from "@/features/session/ConsoleLayout.tsx";
import { queryClient } from "@/features/session/queryClient.ts";
import { setActiveTenantId } from "@/lib/api.ts";

import { renderNested } from "./renderRoutes.tsx";

/** Mounts `page` inside the real console layout at `/app`, as the route tree does. Stub `GET /me` first. */
function renderConsole(page: RouteComponent): void {
  renderNested(ConsoleLayout, page);
}

/** Undoes `renderConsole`: unmounts, empties the console's shared cache and header, and restores fetch. */
function resetConsole(): void {
  cleanup();
  queryClient.clear();
  setActiveTenantId(undefined);
  vi.unstubAllGlobals();
}

export { renderConsole, resetConsole };
