import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { EditPostPage } from "@/features/portfolio/EditPostPage.tsx";

const postRoute = getRouteApi("/app/portfolio/$postId");

function Post(): ReactElement {
  const { postId } = postRoute.useParams();
  return <EditPostPage postId={postId} />;
}

// The editor, its uploads and their polling live in the component, split into its own chunk.
export const Route = createFileRoute("/app/portfolio/$postId")({ component: Post });
