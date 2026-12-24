import type { ReactElement } from "react";

import { useChunk } from "@/lib/useChunk.ts";

import type { Policies } from "./Policies.tsx";
import type { StudioPolicies } from "./policyText.ts";

async function loadPolicies(): Promise<typeof Policies> {
  const module = await import("./Policies.tsx");
  return module.Policies;
}

/**
 * The folded policies in their own chunk, under a session already booked: they were read in full before it was asked
 * for (`BookingSummary`). If it does not load, the page is without them.
 */
function LatePolicies({ policies }: { policies: StudioPolicies | undefined }): ReactElement | undefined {
  const { Part } = useChunk(loadPolicies);
  return Part === undefined ? undefined : <Part policies={policies} />;
}

export { LatePolicies };
