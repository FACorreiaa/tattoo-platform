import { useMutation } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { TextField } from "@/ui/TextField.tsx";

import { pollUrl } from "./pollQueries.ts";

const SECTION_TITLE = "text-xl font-semibold";

/** True when the browser took the text; false where it has no clipboard or refuses. */
async function copy(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return false;
  }
}

/**
 * "Copiar link da sondagem": the poll page's address for an Instagram story's link sticker. The link is
 * known, so it is copied in the press itself, and shown in a field too, for the browser that refuses.
 */
function PollLink({ studioSlug, pollId }: { studioSlug: string; pollId: string }): ReactElement {
  const url = pollUrl(globalThis.location.origin, studioSlug, pollId);
  const copying = useMutation({ mutationFn: copy });
  const { mutate } = copying;
  const press = useCallback(() => {
    mutate(url);
  }, [mutate, url]);
  return (
    <section aria-labelledby="poll-link" className="flex max-w-(--container-prose) flex-col gap-4">
      <h2 id="poll-link" className={SECTION_TITLE}>
        {m.poll_link_title()}
      </h2>
      <p className="text-base text-muted-foreground">{m.poll_link_lead()}</p>
      <TextField label={m.poll_link_field()} value={url} isReadOnly />
      <div className="flex flex-wrap items-center gap-3">
        <Button onPress={press}>{m.poll_link_copy()}</Button>
        {copying.isSuccess ? (
          <output className="text-sm text-muted-foreground">
            {copying.data ? m.poll_link_copied() : m.poll_link_manual()}
          </output>
        ) : undefined}
      </div>
    </section>
  );
}

export { PollLink };
