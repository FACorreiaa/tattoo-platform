import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback, useEffect, useMemo, useState } from "react";

import { MessagePage } from "@/features/public/MessagePage.tsx";
import { BackToStudio } from "@/features/studio/BackToStudio.tsx";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";
import { MAIN_ID } from "@/ui/mainId.ts";

import type { FormAnswer, FormStudio } from "./bookingApi.ts";
import { loadForm, takesBookings } from "./bookingApi.ts";
import { BookingForm } from "./BookingForm.tsx";

/** Nothing to book here, and the two ways on: a quote, or the studio's page. */
function NothingToBook({ studio, title, body }: { studio: FormStudio; title: string; body: string }): ReactElement {
  const params = useMemo(() => ({ slug: studio.slug }), [studio.slug]);
  return (
    <MessagePage title={title} body={body}>
      <div className="flex flex-col items-start gap-4">
        <Link to="/$slug/intake" params={params} className={linkButtonStyles("primary")}>
          {m.intake_ask()}
        </Link>
        <BackToStudio studio={studio} />
      </div>
    </MessagePage>
  );
}

/** The form for the service in the address, or why there is none. */
function ReadyPage({
  answer: { offer, studio },
  serviceId,
}: {
  answer: Extract<FormAnswer, { kind: "ready" }>;
  serviceId: string | undefined;
}): ReactElement {
  if (!takesBookings(offer)) {
    return (
      <NothingToBook studio={studio} title={m.book_closed_title({ studio: studio.name })} body={m.book_closed_body()} />
    );
  }
  const service = offer.services.find(({ id, bookableOnline }) => id === serviceId && bookableOnline);
  if (service === undefined) {
    return <NothingToBook studio={studio} title={m.book_service_gone_title()} body={m.book_service_gone_body()} />;
  }
  return <BookingForm offer={offer} studio={studio} service={service} />;
}

interface BookPageProps {
  slug: string;
  /** The service in the address, which may be none or anything. */
  serviceId: string | undefined;
}

/**
 * `/{slug}/book?service=`: a visitor asks the studio for a time. Public and phone first, with no console code: the
 * plain API client, no query cache. The route keys it by studio and service.
 */
function BookPage({ slug, serviceId }: BookPageProps): ReactElement {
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
  return <ReadyPage answer={answer} serviceId={serviceId} />;
}

export type { BookPageProps };
export { BookPage };
