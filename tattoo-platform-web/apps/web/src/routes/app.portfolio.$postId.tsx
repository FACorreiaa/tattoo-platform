import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { EditPostPage } from "@/features/portfolio/EditPostPage.tsx";
import { PortfolioGate } from "@/features/portfolio/PortfolioGate.tsx";

const postRoute = getRouteApi("/app/portfolio/$postId");

function Post(): ReactElement {
  const { postId } = postRoute.useParams();
  // Without uploads the editor never mounts, so its post is never asked for (ruling T26).
  return (
    <PortfolioGate>
      <EditPostPage postId={postId} />
    </PortfolioGate>
  );
}

// The editor, its uploads and their polling live in the component, split into its own chunk.
export const Route = createFileRoute("/app/portfolio/$postId")({ component: Post });
