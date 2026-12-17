import type { RouteComponent } from "@tanstack/react-router";
import { cleanup, fireEvent } from "@testing-library/react";
import { vi } from "vite-plus/test";

import { ConsoleLayout } from "@/features/session/ConsoleLayout.tsx";
import { queryClient } from "@/features/session/queryClient.ts";
import { setActiveTenantId } from "@/lib/api.ts";

import type { NestedOptions } from "./renderRoutes.tsx";
import { renderNested } from "./renderRoutes.tsx";

/**
 * Mounts `page` inside the real console layout at `/app`, as the route tree does, with any more pages
 * under `/app` (see `renderNested`). Stub `GET /me` first. Returns the current path.
 */
function renderConsole(page: RouteComponent, options: NestedOptions = {}): () => string {
  return renderNested(ConsoleLayout, page, options);
}

/** Undoes `renderConsole`: unmounts, empties the console's shared cache and header, and restores fetch. */
function resetConsole(): void {
  cleanup();
  queryClient.clear();
  setActiveTenantId(undefined);
  vi.unstubAllGlobals();
}

/** Radix opens a menu on the primary button's pointerdown (or Enter, Space, ArrowDown), not on click. */
function openMenu(trigger: HTMLElement): void {
  fireEvent.pointerDown(trigger, { button: 0, ctrlKey: false });
}

export { openMenu, renderConsole, resetConsole };
