import type { RefObject, SubmitEvent } from "react";
import { useCallback, useMemo, useRef } from "react";

import type { AnswerErrors, BookingAnswers } from "./bookingAnswers.ts";
import type { FormStudio, PublicBooking, PublicService } from "./bookingApi.ts";
import { errorsOf, problemOf, takenOf } from "./bookingProblems.ts";
import type { BookingVisit } from "./bookingVisit.ts";
import { changeVisit, DAYS_STEP, useVisit } from "./bookingVisit.ts";
import { answerBooking, sendBooking } from "./sendBooking.ts";
import type { FreeTimes } from "./useFreeTimes.ts";
import { MAX_PERIODS, useFreeTimes } from "./useFreeTimes.ts";

interface BookingFormProps {
  offer: PublicBooking;
  studio: FormStudio;
  service: PublicService;
  /** The artist they came for, chosen until they choose another. */
  artistId: string | undefined;
}

interface BookingFormState {
  visit: BookingVisit;
  /** As in the visit, but for the artist while nobody chose: the one they came for, or the only one. */
  answers: BookingAnswers;
  errors: AnswerErrors;
  /** Why the last send did not go through, when that is about no single answer. */
  problem: string | undefined;
  /** Why the chosen time was refused, when it was: said beside the times. */
  taken: string | undefined;
  /** The request goes to the client of the visitor's personal link. */
  isKnown: boolean;
  times: FreeTimes;
}

/** The form as it stands. */
function useBookingForm({ offer, studio, service, artistId }: BookingFormProps, visitId: string): BookingFormState {
  const visit = useVisit(visitId);
  const { slug, visitor, phoneCountry } = studio;
  const { artists, timeZone } = offer;
  const isKnown = visitor.known && !visit.isNotKnown;
  const presetId = artists.length === 1 ? artists[0]?.id : artistId;
  const answers = useMemo(
    () => ({ ...visit.answers, artistId: visit.answers.artistId || (presetId ?? "") }),
    [presetId, visit.answers],
  );
  const opensOn = artists.find(({ id }) => id === answers.artistId)?.from;
  const question = { slug, serviceId: service.id, artistId: answers.artistId };
  const times = useFreeTimes(question, { timeZone, opensOn }, visit);
  const errors = errorsOf(visit, answers, { isKnown, phoneCountry });
  return { visit, answers, errors, problem: problemOf(visit), taken: takenOf(visit), isKnown, times };
}

interface BookingFormActions {
  change: (patch: Partial<BookingAnswers>) => void;
  /** The personal link is someone else's: they are asked who they are. */
  notMe: () => void;
  /** Shows more days: all the rest there can be are read once the ones read run out, so one press always tells. */
  moreDays: () => void;
  /** Reads the free times again. */
  readAgain: () => void;
  submit: (event: SubmitEvent<HTMLFormElement>) => void;
  /** The field no person sees. */
  trap: RefObject<HTMLInputElement | null>;
}

/** What the visitor can do to the form. */
function useBookingActions(
  { studio: { slug, phoneCountry }, service }: Pick<BookingFormProps, "service" | "studio">,
  visitId: string,
  state: BookingFormState,
): BookingFormActions {
  const trap = useRef<HTMLInputElement>(null);
  const { isKnown } = state;
  const { artistId } = state.answers;
  const dayCount = state.times.days.size;
  const change = useCallback(
    (patch: Partial<BookingAnswers>) => {
      answerBooking(visitId, patch);
    },
    [visitId],
  );
  const notMe = useCallback(() => {
    changeVisit(visitId, () => ({ isNotKnown: true }));
  }, [visitId]);
  const moreDays = useCallback(() => {
    changeVisit(visitId, ({ shownDays, periods }) => {
      const wanted = shownDays + DAYS_STEP;
      return { shownDays: wanted, periods: wanted > dayCount ? MAX_PERIODS : periods };
    });
  }, [dayCount, visitId]);
  const readAgain = useCallback(() => {
    changeVisit(visitId, ({ reads }) => ({ reads: reads + 1 }));
  }, [visitId]);
  const submit = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      const website = trap.current?.value ?? "";
      void sendBooking({ visitId, slug, serviceId: service.id, artistId, isKnown, phoneCountry, website });
    },
    [artistId, isKnown, phoneCountry, service.id, slug, visitId],
  );
  return { change, notMe, moreDays, readAgain, submit, trap };
}

export type { BookingFormProps };
export { useBookingActions, useBookingForm };
