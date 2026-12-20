import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { PollPage } from "@/features/polls/console/PollPage.tsx";

const pollRoute = getRouteApi("/app/polls/$pollId");

function Poll(): ReactElement {
  const { pollId } = pollRoute.useParams();
  return <PollPage pollId={pollId} />;
}

// Component only: the guest check and the poll's state live in the component, split away with it.
export const Route = createFileRoute("/app/polls/$pollId")({ component: Poll });
