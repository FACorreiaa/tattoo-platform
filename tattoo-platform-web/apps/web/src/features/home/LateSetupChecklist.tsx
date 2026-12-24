import type { ReactElement } from "react";

import { useChunk } from "@/lib/useChunk.ts";

import type { SetupChecklist } from "./SetupChecklist.tsx";

async function loadChecklist(): Promise<typeof SetupChecklist> {
  const module = await import("./SetupChecklist.tsx");
  return module.SetupChecklist;
}

/** The owner's checklist, in its own chunk: most visits, and everyone else's, have none. */
function LateSetupChecklist({ studioSlug }: { studioSlug: string }): ReactElement | undefined {
  const { Part } = useChunk(loadChecklist);
  return Part === undefined ? undefined : <Part studioSlug={studioSlug} />;
}

export { LateSetupChecklist };
