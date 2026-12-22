import type { ReactElement } from "react";
import { useMemo } from "react";

import type { StepProps } from "@/features/intake/stepProps.ts";
import type { StepId } from "@/features/intake/steps.ts";
import { SummaryList } from "@/features/intake/SummaryList.tsx";
import type { SentIntake } from "@/features/intake/useSend.ts";
import { BackToStudio } from "@/features/studio/PostLinks.tsx";
import { m } from "@/paraglide/messages.js";
import { PAGE_TITLE } from "@/ui/typography.ts";

interface SummaryProps extends Pick<StepProps, "answers" | "client" | "intake" | "uploads"> {
  onEdit: (step: StepId) => void;
}

/** Every answer before it is sent, each step with its way back. "Enviar" is the frame's button. */
function Summary({ intake, answers, uploads, client, onEdit }: SummaryProps): ReactElement {
  return (
    <SummaryList
      answers={answers}
      references={uploads.items}
      client={client}
      minSessionCents={intake.minSessionCents}
      onEdit={onEdit}
    />
  );
}

/** When the studio usually answers, if it says so. */
function replyText(days: number | undefined): string | undefined {
  if (days === undefined) {
    return undefined;
  }
  return days === 1 ? m.intake_sent_reply_one() : m.intake_sent_reply_other({ days: String(days) });
}

/** That the images added since did not go with a request that had arrived. */
function missedText(count: number): string | undefined {
  if (count === 0) {
    return undefined;
  }
  return count === 1 ? m.intake_sent_missed_one() : m.intake_sent_missed_other({ count: String(count) });
}

interface ConfirmationProps extends Pick<StepProps, "intake" | "uploads"> {
  slug: string;
  sent: SentIntake;
}

/** The studio has it: when it answers, and what was sent, unless that may not be what is on the page now. */
function Confirmation({ slug, intake, uploads, sent }: ConfirmationProps): ReactElement {
  const { answers, client, already, replyDays } = sent;
  const { studioName, minSessionCents } = intake;
  const studio = useMemo(() => ({ slug, name: studioName }), [slug, studioName]);
  const reply = replyText(replyDays);
  const missed = missedText(sent.missed);
  return (
    <>
      <div className="flex flex-col gap-4">
        <h1 tabIndex={-1} className={PAGE_TITLE}>
          {m.intake_sent_title()}
        </h1>
        <p className="text-base">
          {already ? m.intake_sent_already({ studio: studioName }) : m.intake_sent_body({ studio: studioName })}
        </p>
        {missed !== undefined && <p className="text-base">{missed}</p>}
        {reply !== undefined && <p className="text-base">{reply}</p>}
        <BackToStudio studio={studio} />
      </div>
      {!already && (
        <SummaryList answers={answers} references={uploads.items} client={client} minSessionCents={minSessionCents} />
      )}
    </>
  );
}

export { Confirmation, Summary };
