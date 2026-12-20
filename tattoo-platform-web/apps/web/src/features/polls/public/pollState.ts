import type { PublicStudio } from "@/features/studio/loadStudio.ts";
import { m } from "@/paraglide/messages.js";

import type { PollAnswer, PublicPoll } from "./publicPoll.ts";

/** Where the poll page is: loading, the poll open or closed, after the vote, or one of the two dead ends. */
type Step =
  | { kind: "loading" }
  | { kind: "open"; poll: PublicPoll; studio: PublicStudio }
  | { kind: "closed"; poll: PublicPoll; studio: PublicStudio }
  | { kind: "voted"; studio: PublicStudio }
  | { kind: "missing" }
  | { kind: "failed" };

function stepOf(answer: PollAnswer): Step {
  if ("failed" in answer) {
    return { kind: "failed" };
  }
  if (!answer.found) {
    return { kind: "missing" };
  }
  return { kind: answer.poll.state, poll: answer.poll, studio: answer.studio };
}

function titleOf(step: Step): string {
  if (step.kind === "open" || step.kind === "closed") {
    return step.poll.question;
  }
  if (step.kind === "voted") {
    return m.public_poll_thanks_title();
  }
  if (step.kind === "missing") {
    return m.public_poll_not_found_title();
  }
  return step.kind === "failed" ? m.public_poll_failed_title() : m.common_loading();
}

export type { Step };
export { stepOf, titleOf };
