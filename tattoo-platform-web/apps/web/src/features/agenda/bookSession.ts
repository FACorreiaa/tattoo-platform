import { isPhone } from "@/features/intake/contact.ts";
import { characterCount } from "@/features/portfolio/portfolioQueries.ts";
import { m } from "@/paraglide/messages.js";

import type { BookContext, BookDraft, BookErrors } from "./bookDraft.ts";
import { reachWho } from "./bookingReach.ts";
import type { Part } from "./bookWork.ts";
import { checkWork, isName } from "./bookWork.ts";
import { isAhead, mailChoice } from "./clientNews.ts";
import type { AppointmentInput } from "./sessionQueries.ts";
import { checkTime } from "./sessionTime.ts";
import { MAX_NOTE } from "./timeOffForm.ts";

/** What is wrong with the ways to reach the contact. The API judges the email and the handle: here, that there is one. */
function phoneError(
  { phone, email, instagram }: Pick<BookDraft, "email" | "instagram" | "phone">,
  phoneCountry: BookContext["phoneCountry"],
): string | undefined {
  if (phone === "") {
    return email === "" && instagram === "" ? m.session_contact_required() : undefined;
  }
  return isPhone(phone, phoneCountry) ? undefined : m.intake_phone_error();
}

function checkContact(
  draft: BookDraft,
  phoneCountry: BookContext["phoneCountry"],
): Part<Pick<AppointmentInput, "contact">> {
  const name = draft.name.trim();
  const [phone, email, instagram] = [draft.phone.trim(), draft.email.trim(), draft.instagram.trim()];
  const wrongPhone = phoneError({ phone, email, instagram }, phoneCountry);
  const errors: BookErrors = {
    ...(isName(name) ? {} : { name: m.services_error_name() }),
    ...(wrongPhone === undefined ? {} : { phone: wrongPhone }),
  };
  const ways = {
    ...(phone === "" ? {} : { phone }),
    ...(email === "" ? {} : { email }),
    ...(instagram === "" ? {} : { instagram }),
  };
  return { errors, input: { contact: { name, ...ways } } };
}

function checkWho(
  draft: BookDraft,
  { lead, phoneCountry }: BookContext,
): Part<Pick<AppointmentInput, "clientId" | "contact" | "intakeId">> {
  if (lead !== undefined) {
    return { errors: {}, input: { intakeId: lead.id } };
  }
  if (draft.isNewContact) {
    return checkContact(draft, phoneCountry);
  }
  return draft.client === undefined
    ? { errors: { client: m.session_client_error() } }
    : { errors: {}, input: { clientId: draft.client.id } };
}

function checkBooking(draft: BookDraft, context: BookContext): Part<AppointmentInput> {
  const { timeZone, services, lead } = context;
  const who = checkWho(draft, context);
  const work = checkWork(draft, services);
  const time = checkTime(draft, timeZone);
  const internalNote = draft.note.trim();
  const errors: BookErrors = {
    ...who.errors,
    ...work.errors,
    ...time.errors,
    ...(characterCount(internalNote) > MAX_NOTE ? { note: m.agenda_error_note() } : {}),
  };
  if (Object.keys(errors).length > 0 || !("when" in time)) {
    return { errors };
  }
  const extra = {
    ...(internalNote === "" ? {} : { internalNote }),
    ...mailChoice(reachWho(draft, lead), !isAhead(time.when.startsAt), draft.isTold),
  };
  return { errors, input: { artistId: draft.artist, ...who.input, ...work.input, ...time.when, ...extra } };
}

export { checkBooking };
