import type { ReactElement } from "react";
import { useCallback, useState } from "react";

import { useChunk } from "@/lib/useChunk.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { Page } from "./beacon.ts";
import type { ConsentNotice, ConsentNoticeProps } from "./ConsentNotice.tsx";
import { rememberLater, saidLater } from "./laterChoice.ts";
import { useCountVisit } from "./useCountVisit.ts";
import { useVisitor } from "./useVisitor.ts";

// A chunk of its own, asked for only when there is someone to ask (ruling 10): most visitors never
// download it.
async function loadConsentNotice(): Promise<typeof ConsentNotice> {
  const module = await import("./ConsentNotice.tsx");
  return module.ConsentNotice;
}

/** The notice; nothing while its chunk is on its way, nor if it does not load: they are asked on another visit. */
function LateNotice({ studio, onAccept, onLater, isPending, failed }: ConsentNoticeProps): ReactElement | undefined {
  const { Part } = useChunk(loadConsentNotice);
  return Part === undefined ? undefined : (
    <Part studio={studio} onAccept={onAccept} onLater={onLater} isPending={isPending} failed={failed} />
  );
}

/**
 * The part of a studio's public footer that is about the visitor, loaded after the page in its own
 * chunk. For someone who came by a personal link and was never asked, the consent notice; once they
 * accepted, "Deixar de partilhar". Anyone else (no link, another studio's link, a revoked one) gets nothing.
 * It also counts that `counted`, the page it is on, was opened: here, so that the first load does not carry it.
 */
function VisitorFooter({
  slug,
  studio,
  counted,
}: {
  slug: string;
  studio: string;
  counted?: Page | undefined;
}): ReactElement | undefined {
  useCountVisit(slug, counted);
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
      <LateNotice studio={studio} onAccept={accept} onLater={notNow} isPending={pending} failed={failed} />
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
