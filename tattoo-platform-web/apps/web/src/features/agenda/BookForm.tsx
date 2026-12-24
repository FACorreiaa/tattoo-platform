import type { ReactElement } from "react";

import type { Intake } from "@/features/intakes/intakeQueries.ts";
import { m } from "@/paraglide/messages.js";

import { BookExtras } from "./BookExtras.tsx";
import { SaveBar } from "./SaveBar.tsx";
import { TimeFields } from "./TimeFields.tsx";
import type { Booking } from "./useBookForm.ts";
import { useBookForm } from "./useBookForm.ts";
import { WhoFields } from "./WhoFields.tsx";
import { WorkFields } from "./WorkFields.tsx";

interface BookFormProps extends Booking {
  /** The lead it is for. */
  lead: Intake | undefined;
}

/** A new session: who it is for, what it is, and when. */
function BookForm({ lead, ...booking }: BookFormProps): ReactElement {
  const { artists, phoneCountry, services, studioSlug, timeZone } = booking;
  const form = useBookForm({ ...booking, lead });
  const { draft, change, patch, errors, fieldsRef, submit } = form;
  return (
    <form noValidate onSubmit={submit} className="flex max-w-(--container-prose) flex-col gap-8">
      <div ref={fieldsRef} className="flex flex-col gap-6">
        <WhoFields
          lead={lead}
          studioSlug={studioSlug}
          draft={draft}
          change={change}
          patch={patch}
          errors={errors}
          phoneCountry={phoneCountry}
        />
        <WorkFields services={services} draft={draft} change={change} patch={patch} errors={errors} />
        <TimeFields draft={draft} patch={patch} errors={errors} timeZone={timeZone} artists={artists} />
        <BookExtras draft={draft} change={change} errors={errors} lead={lead} timeZone={timeZone} />
      </div>
      <SaveBar form={form} variant="primary" label={m.session_book()} saved={m.session_booked()} />
    </form>
  );
}

export { BookForm };
