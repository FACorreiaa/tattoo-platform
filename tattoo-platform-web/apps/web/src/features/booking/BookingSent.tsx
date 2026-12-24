import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback, useMemo, useRef, useState } from "react";

import { copyText } from "@/lib/copyText.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { TextField } from "@/ui/TextField.tsx";
import { PAGE_TITLE } from "@/ui/typography.ts";

import type { FormStudio } from "./bookingApi.ts";
import { momentText, zoneNote } from "./bookingText.ts";
import type { SentBooking } from "./bookingVisit.ts";

/** The private link to copy. By hand, already selected, where the browser refuses. */
function PrivateLink({ url }: { url: string }): ReactElement {
  const field = useRef<HTMLInputElement>(null);
  const [note, setNote] = useState("");
  const copy = useCallback(() => {
    void (async () => {
      const isCopied = await copyText(url);
      setNote(isCopied ? m.poll_link_copied() : m.poll_link_manual());
      if (!isCopied) {
        field.current?.select();
      }
    })();
  }, [url]);
  return (
    <div className="flex flex-col gap-4">
      <TextField label={m.book_sent_link()} value={url} isReadOnly inputRef={field} />
      <div className="flex flex-wrap items-center gap-4">
        <Button variant="primary" onPress={copy}>
          {m.book_sent_copy()}
        </Button>
        <output className="text-base">{note}</output>
      </div>
    </div>
  );
}

/** Whether an email will come, and where. */
function mailText({ email, isKnown }: SentBooking): string {
  if (isKnown) {
    return m.book_sent_known();
  }
  return email === "" ? m.book_sent_no_email() : m.book_sent_email({ email });
}

/** The studio has the request: until when it can answer, and the link that is the visitor's only way back to it. */
function BookingSent({
  studio: { slug, name },
  sent,
  timeZone,
}: {
  studio: FormStudio;
  sent: SentBooking;
  timeZone: string;
}): ReactElement {
  const { token, expiresAt } = sent;
  const params = useMemo(() => ({ slug, token }), [slug, token]);
  const zone = zoneNote(timeZone);
  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-col gap-4">
        <h1 tabIndex={-1} className={PAGE_TITLE}>
          {m.book_sent_title()}
        </h1>
        <p className="text-base">{m.book_sent_body({ studio: name, date: momentText(expiresAt, timeZone) })}</p>
        {zone === undefined ? undefined : <p className="text-base text-muted-foreground">{zone}</p>}
      </div>
      <PrivateLink url={`${globalThis.location.origin}/${slug}/booking/${token}`} />
      <p className="text-base">{m.book_sent_keep()}</p>
      <p className="text-base">{mailText(sent)}</p>
      <Link
        to="/$slug/booking/$token"
        params={params}
        className="inline-flex min-h-11 items-center self-start text-base text-primary-text underline decoration-1 underline-offset-4"
      >
        {m.book_sent_open()}
      </Link>
    </div>
  );
}

export { BookingSent };
