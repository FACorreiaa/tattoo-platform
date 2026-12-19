import type { ReactElement } from "react";
import { lazy, Suspense, useCallback, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { rememberLater, saidLater } from "./laterChoice.ts";
import { useVisitor } from "./useVisitor.ts";

// A chunk of its own, asked for only when there is someone to ask (ruling 10): most visitors never
// download it.
const ConsentNotice = lazy(async () => {
  const module = await import("./ConsentNotice.tsx");
  return { default: module.ConsentNotice };
});

/**
 * The part of a studio's public footer that is about the visitor, loaded after the page in its own
 * chunk. For someone who came by a personal link and was never asked, the consent notice; once they
 * accepted, "Deixar de partilhar". Anyone else (no link, another studio's link, a revoked one) gets nothing.
 */
function VisitorFooter({ slug, studio }: { slug: string; studio: string }): ReactElement | undefined {
  const { visitor, pending, failed, decide } = useVisitor(slug);
  const [later, setLater] = useState(() => saidLater(slug));
  const [withdrew, setWithdrew] = useState(false);
  const accept = useCallback(() => {
    void decide(true);
  }, [decide]);
  const notNow = useCallback(() => {
    rememberLater(slug);
    setLater(true);
  }, [slug]);
  const withdraw = useCallback(() => {
    const run = async (): Promise<void> => {
      setWithdrew(await decide(false));
    };
    void run();
  }, [decide]);

  if (!visitor.known) {
    return undefined;
  }
  if (visitor.consent === "unasked") {
    return later ? undefined : (
      <Suspense>
        <ConsentNotice studio={studio} onAccept={accept} onLater={notNow} isPending={pending} failed={failed} />
      </Suspense>
    );
  }
  if (visitor.consent === "granted") {
    return (
      <div className="flex flex-col items-start gap-2">
        <Button isPending={pending} onPress={withdraw}>
          {m.visitor_withdraw()}
        </Button>
        {failed && <ErrorNote>{m.visitor_withdraw_failed()}</ErrorNote>}
      </div>
    );
  }
  return withdrew ? (
    <output className="text-sm text-muted-foreground">{m.visitor_withdrawn({ studio })}</output>
  ) : undefined;
}

export { VisitorFooter };
