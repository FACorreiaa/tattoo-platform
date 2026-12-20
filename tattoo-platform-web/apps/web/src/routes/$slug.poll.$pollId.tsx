import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { PollPage } from "@/features/polls/public/PollPage.tsx";

const pollRoute = getRouteApi("/$slug/poll/$pollId");

function Poll(): ReactElement {
  const { slug, pollId } = pollRoute.useParams();
  return <PollPage slug={slug} pollId={pollId} />;
}

// Public and component only: no loader, so nothing of it lands in the chunk every public page loads.
export const Route = createFileRoute("/$slug/poll/$pollId")({ component: Poll });
