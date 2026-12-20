import { Link } from "@tanstack/react-router";
import type { ReactElement, ReactNode } from "react";
import { useEffect, useMemo, useRef } from "react";

import type { PublicStudio } from "@/features/studio/loadStudio.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { PAGE_TITLE } from "@/ui/typography.ts";

import type { Step } from "./pollState.ts";

/** The way to the studio's page: a text link in the ink, 44 px tall. */
function StudioLink({ studio }: { studio: PublicStudio }): ReactElement {
  const params = useMemo(() => ({ slug: studio.slug }), [studio.slug]);
  return (
    <Link
      to="/$slug"
      params={params}
      className="inline-flex min-h-11 items-center self-start text-base text-primary-text underline decoration-1 underline-offset-4"
    >
      {m.public_poll_studio_link({ studio: studio.name })}
    </Link>
  );
}

/** The page's heading, with whose poll it is above it and one sentence below when there is one. */
function Heading({
  title,
  studio,
  body,
  focus = false,
}: {
  title: string;
  studio?: string;
  body?: string;
  /** Takes focus when it appears: it replaced the form the visitor was in. */
  focus?: boolean;
}): ReactElement {
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (focus) {
      heading.current?.focus();
    }
  }, [focus]);
  return (
    <div className="flex flex-col gap-4">
      {studio === undefined ? undefined : <p className="text-sm text-muted-foreground">{studio}</p>}
      <h1 ref={heading} tabIndex={focus ? -1 : undefined} className={PAGE_TITLE}>
        {title}
      </h1>
      {body === undefined ? undefined : <p className="text-base text-muted-foreground">{body}</p>}
    </div>
  );
}

interface PollBodyProps {
  step: Step;
  retry: () => void;
  /** The vote form, shown under the question while the poll is open. */
  children: ReactNode;
}

/** What the poll page shows at `step`. */
function PollBody({ step, retry, children }: PollBodyProps): ReactNode {
  if (step.kind === "loading") {
    return <output className="text-lg text-muted-foreground">{m.common_loading()}</output>;
  }
  if (step.kind === "open") {
    return (
      <>
        <Heading title={step.poll.question} studio={step.studio.name} />
        {children}
      </>
    );
  }
  if (step.kind === "closed") {
    return (
      <>
        <Heading title={step.poll.question} studio={step.studio.name} body={m.public_poll_closed()} />
        <StudioLink studio={step.studio} />
      </>
    );
  }
  if (step.kind === "voted") {
    return (
      <>
        <Heading
          focus
          title={m.public_poll_thanks_title()}
          body={m.public_poll_thanks_body({ studio: step.studio.name })}
        />
        <StudioLink studio={step.studio} />
      </>
    );
  }
  if (step.kind === "missing") {
    return <Heading title={m.public_poll_not_found_title()} body={m.public_poll_not_found_body()} />;
  }
  return (
    <>
      <Heading title={m.public_poll_failed_title()} body={m.public_poll_failed_body()} />
      <Button variant="primary" className="self-start" onPress={retry}>
        {m.common_retry()}
      </Button>
    </>
  );
}

export { PollBody };
