import type { ReactElement } from "react";

import { useChunk } from "@/lib/useChunk.ts";

import type { HowItWorks } from "./HowItWorks.tsx";

async function loadHowItWorks(): Promise<typeof HowItWorks> {
  const module = await import("./HowItWorks.tsx");
  return module.HowItWorks;
}

/**
 * The three steps from idea to session, for a studio with nothing to show yet, and only then, so in a chunk of
 * their own. If it does not load, the page is without them.
 */
function LateHowItWorks(): ReactElement | undefined {
  const { Part } = useChunk(loadHowItWorks);
  return Part === undefined ? undefined : (
    <div className="mx-auto w-full max-w-page px-4 pt-16 sm:px-6">
      <Part />
    </div>
  );
}

export { LateHowItWorks };
