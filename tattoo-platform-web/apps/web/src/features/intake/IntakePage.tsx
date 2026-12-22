import type { ReactElement } from "react";
import { useCallback, useEffect, useState } from "react";

import { MessagePage } from "@/features/public/MessagePage.tsx";
import type { Visitor } from "@/features/visitor/useVisitor.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { MAIN_ID } from "@/ui/mainId.ts";

import type { PublicIntake } from "./decline.ts";
import { getIntake } from "./intakeApi.ts";
import { OpenIntake } from "./OpenIntake.tsx";

type PageState =
  | { kind: "loading" }
  | { kind: "missing" }
  | { kind: "failed" }
  | { kind: "open"; intake: PublicIntake; visitor: Visitor };

async function load(slug: string): Promise<PageState> {
  const answer = await getIntake(slug);
  if ("failed" in answer) {
    return { kind: "failed" };
  }
  return answer.found ? { kind: "open", intake: answer.intake, visitor: answer.visitor } : { kind: "missing" };
}

/** No form to show yet, or at all. */
function NoIntake({ kind, retry }: { kind: "failed" | "loading" | "missing"; retry: () => void }): ReactElement {
  if (kind === "loading") {
    return (
      <main id={MAIN_ID} className="min-h-dvh bg-background p-4 text-foreground">
        <output className="text-lg text-muted-foreground">{m.common_loading()}</output>
      </main>
    );
  }
  if (kind === "missing") {
    return <MessagePage title={m.studio_not_found_title()} body={m.studio_not_found_body()} />;
  }
  return (
    <MessagePage title={m.intake_failed_title()} body={m.public_poll_failed_body()}>
      <Button variant="primary" className="self-start" onPress={retry}>
        {m.common_retry()}
      </Button>
    </MessagePage>
  );
}

/**
 * `/{slug}/intake`: a visitor asks the studio for a quote. Public and phone first, with no console code: the
 * plain API client, no query cache. The answers stay in the browser until they are sent, so the slug must
 * not change under it: the route keys it.
 */
function IntakePage({ slug }: { slug: string }): ReactElement {
  const [state, setState] = useState<PageState>({ kind: "loading" });
  useEffect(() => {
    let live = true;
    const open = async (): Promise<void> => {
      const next = await load(slug);
      if (live) {
        setState(next);
      }
    };
    void open();
    return () => {
      live = false;
    };
  }, [slug]);
  // Pressed on the page, so it is still mounted when the answer comes back.
  const retry = useCallback(() => {
    setState({ kind: "loading" });
    const again = async (): Promise<void> => {
      setState(await load(slug));
    };
    void again();
  }, [slug]);
  const refreshRules = useCallback(async () => {
    const next = await load(slug);
    if (next.kind !== "open") {
      return undefined;
    }
    // Only the rules: who the visitor is does not change under a form they are filling in.
    setState((current) => (current.kind === "open" ? { ...current, intake: next.intake } : current));
    return next.intake;
  }, [slug]);
  const gone = useCallback(() => {
    setState({ kind: "missing" });
  }, []);
  if (state.kind !== "open") {
    return <NoIntake kind={state.kind} retry={retry} />;
  }
  const { intake, visitor } = state;
  return <OpenIntake slug={slug} intake={intake} visitor={visitor} refreshRules={refreshRules} onGone={gone} />;
}

export { IntakePage };
