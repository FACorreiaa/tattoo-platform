import type { ReactElement } from "react";

import { BackToStudio } from "@/features/studio/BackToStudio.tsx";
import { m } from "@/paraglide/messages.js";
import { PAGE_TITLE } from "@/ui/typography.ts";

import { serviceFacts } from "./bookingText.ts";
import type { BookingFormProps } from "./useBookingForm.ts";

/** What is being booked, and the way back. */
function BookingHeading({ service, studio }: Pick<BookingFormProps, "service" | "studio">): ReactElement {
  return (
    <div className="flex flex-col gap-4">
      <BackToStudio studio={studio} />
      <h1 tabIndex={-1} className={PAGE_TITLE}>
        {m.book_title({ service: service.name })}
      </h1>
      <p className="text-base text-muted-foreground tabular-nums">{serviceFacts(service)}</p>
      {service.description === "" ? undefined : (
        <p className="text-base wrap-anywhere whitespace-pre-line">{service.description}</p>
      )}
    </div>
  );
}

export { BookingHeading };
