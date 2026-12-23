import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { loadPostPage } from "@/features/studio/loadStudio.ts";
import { PostRoute } from "@/features/studio/PostRoute.tsx";

const postRoute = getRouteApi("/$slug/p/$postId");

function Post(): ReactElement {
  return <PostRoute lookup={postRoute.useLoaderData()} />;
}

/** A studio's published post, linked from its gallery. */
export const Route = createFileRoute("/$slug/p/$postId")({
  loader: ({ params }) => loadPostPage(params.slug, params.postId),
  component: Post,
});
