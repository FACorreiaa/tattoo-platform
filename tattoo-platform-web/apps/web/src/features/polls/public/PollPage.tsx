import type { ReactElement } from "react";
import { useCallback, useEffect, useState } from "react";

import { Preferences } from "@/features/theme/Preferences.tsx";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { CenteredPage } from "@/ui/CenteredPage.tsx";

import { PollBody } from "./PollBody.tsx";
import type { Step } from "./pollState.ts";
import { stepOf, titleOf } from "./pollState.ts";
import type { PollVoteInput } from "./publicPoll.ts";
import { getPublicPoll, votePublicPoll } from "./publicPoll.ts";
import { VoteForm } from "./VoteForm.tsx";

/**
 * `/{slug}/poll/{pollId}`: a studio's poll, opened from an Instagram story. Public and phone first, with
 * no console code: the plain API client, no query cache. A visitor who came by their personal link votes
 * as themselves; anyone else gives an Instagram handle, and is told the studio sees it. The language is
 * the visitor's.
 */
function PollPage({ slug, pollId }: { slug: string; pollId: string }): ReactElement {
  const [step, setStep] = useState<Step>({ kind: "loading" });
  useEffect(() => {
    let live = true;
    const load = async (): Promise<void> => {
      const answer = await getPublicPoll(slug, pollId);
      if (live) {
        setStep(stepOf(answer));
      }
    };
    void load();
    return () => {
      live = false;
    };
  }, [slug, pollId]);
  // Pressed on the page, so it is still mounted when the answer comes back.
  const retry = useCallback(() => {
    setStep({ kind: "loading" });
    const load = async (): Promise<void> => {
      setStep(stepOf(await getPublicPoll(slug, pollId)));
    };
    void load();
  }, [slug, pollId]);
  const vote = useCallback((input: PollVoteInput) => votePublicPoll(slug, pollId, input), [slug, pollId]);
  const voted = useCallback(() => {
    setStep((current) => (current.kind === "open" ? { kind: "voted", studio: current.studio } : current));
  }, []);
  const closed = useCallback(() => {
    setStep((current) => (current.kind === "open" ? { ...current, kind: "closed" } : current));
  }, []);
  const gone = useCallback(() => {
    setStep({ kind: "missing" });
  }, []);
  useDocumentTitle(titleOf(step));
  return (
    <CenteredPage corner={Preferences}>
      <PollBody step={step} retry={retry}>
        {step.kind === "open" && (
          <VoteForm poll={step.poll} vote={vote} onVoted={voted} onClosed={closed} onGone={gone} onReload={retry} />
        )}
      </PollBody>
    </CenteredPage>
  );
}

export { PollPage };
