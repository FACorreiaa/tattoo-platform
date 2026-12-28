import type { ReactElement } from "react";

import { ArtistField } from "./ArtistField.tsx";
import { BookingHeading } from "./BookingHeading.tsx";
import { BookingSummary } from "./BookingSummary.tsx";
import { ContactStep } from "./ContactStep.tsx";
import { TimeStep } from "./TimeStep.tsx";
import { Trap } from "./Trap.tsx";
import type { BookingFormProps } from "./useBookingForm.ts";
import { useBookingActions, useBookingForm } from "./useBookingForm.ts";

/** The one form: who with, when, who asks, and what it comes to. */
function OpenForm({ offer, studio, service, artistId, visitId }: BookingFormProps & { visitId: string }): ReactElement {
  const form = useBookingForm({ offer, studio, service, artistId }, visitId);
  const { visit, answers, errors, problem, taken, isKnown, times } = form;
  const actions = useBookingActions({ studio, service }, visitId, form);
  const { change, notMe, moreDays, readAgain, submit, trap } = actions;
  return (
    <form noValidate className="flex flex-col gap-12" onSubmit={submit}>
      <BookingHeading service={service} studio={studio} />
      <div className="flex flex-col gap-6">
        <ArtistField artists={offer.artists} value={answers.artistId} error={errors.artistId} onChange={change} />
        {answers.artistId === "" ? undefined : (
          <TimeStep
            key={answers.artistId}
            slug={studio.slug}
            timeZone={offer.timeZone}
            answers={answers}
            errors={errors}
            taken={taken}
            onChange={change}
            times={times}
            shownDays={visit.shownDays}
            onMoreDays={moreDays}
            onRetry={readAgain}
          />
        )}
      </div>
      {/* With no time to ask for there is nothing to send: only another artist, or a quote. */}
      {times.isNone ? undefined : (
        <>
          <ContactStep
            answers={answers}
            errors={errors}
            onChange={change}
            client={isKnown ? studio.visitor : undefined}
            onNotMe={notMe}
            isLinkGone={visit.isLinkGone}
            phoneCountry={studio.phoneCountry}
          />
          <Trap inputRef={trap} />
          <BookingSummary
            offer={offer}
            studio={studio}
            service={service}
            artistId={answers.artistId}
            startsAt={answers.startsAt}
            problem={problem}
            isSending={visit.outcome.kind === "sending"}
          />
        </>
      )}
    </form>
  );
}

export { OpenForm };
