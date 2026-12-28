import type { ReactElement } from "react";
import { useCallback, useEffect, useState } from "react";

import { MessagePage } from "@/features/public/MessagePage.tsx";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { MAIN_ID } from "@/ui/mainId.ts";

import type { FormAnswer } from "./bookingApi.ts";
import { loadForm } from "./bookingApi.ts";
import { ReadyPage } from "./ReadyPage.tsx";

interface BookPageProps {
  slug: string;
  /** The service in the address, which may be none or anything. */
  serviceId: string | undefined;
  /** The artist in the address, likewise. */
  artistId: string | undefined;
}

/**
 * `/{slug}/book?service=&artist=`: a visitor asks the studio for a time. Public and phone first, with no console
 * code: the plain API client, no query cache. The route keys it by studio and service.
 */
function BookPage({ slug, serviceId, artistId }: BookPageProps): ReactElement {
  const [answer, setAnswer] = useState<FormAnswer>();
  useEffect(() => {
    let live = true;
    const open = async (): Promise<void> => {
      const next = await loadForm(slug);
      if (live) {
        setAnswer(next);
      }
    };
    void open();
    return () => {
      live = false;
    };
  }, [slug]);
  // Pressed on the page, so it is still mounted when the answer comes back.
  const retry = useCallback(() => {
    setAnswer(undefined);
    void (async () => {
      setAnswer(await loadForm(slug));
    })();
  }, [slug]);
  if (answer === undefined) {
    return (
      <main id={MAIN_ID} className="min-h-dvh bg-background p-4 text-foreground">
        <output className="text-lg text-muted-foreground">{m.common_loading()}</output>
      </main>
    );
  }
  if (answer.kind === "missing") {
    return <MessagePage title={m.studio_not_found_title()} body={m.studio_not_found_body()} />;
  }
  if (answer.kind === "failed") {
    return (
      <MessagePage title={m.book_failed_title()} body={m.page_failed_body()}>
        <Button variant="primary" className="self-start" onPress={retry}>
          {m.common_retry()}
        </Button>
      </MessagePage>
    );
  }
  return <ReadyPage answer={answer} serviceId={serviceId} artistId={artistId} />;
}

export type { BookPageProps };
export { BookPage };
