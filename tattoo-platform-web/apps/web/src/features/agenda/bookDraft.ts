import type { ClientRef } from "@/features/clients/clientQueries.ts";
import type { PhoneCountry } from "@/features/intake/contact.ts";
import type { Intake } from "@/features/intakes/intakeQueries.ts";

import { NEW_SERVICE } from "./serviceForm.ts";
import type { Service } from "./serviceQueries.ts";
import type { TimeDraft } from "./sessionTime.ts";

/** A new session as it is typed. */
interface BookDraft extends TimeDraft {
  /** What is typed in the client's field. */
  clientText: string;
  /** The client picked from the list, and whether a mail can reach them. */
  client: (ClientRef & { hasEmail: boolean }) | undefined;
  /** The contact below is who it is for, not `client`. */
  isNewContact: boolean;
  name: string;
  phone: string;
  email: string;
  instagram: string;
  /** A service's id, or "" for other work, which needs a name. */
  service: string;
  serviceName: string;
  price: string;
  /** What `price` was filled with when the service was chosen; its price may have changed since. */
  servicePrice: number | undefined;
  /** `price` is agreed as it stands, though it is still the one that was filled in. */
  isAgreed: boolean;
  note: string;
  /** The client is told of it. */
  isTold: boolean;
}

/** What is wrong with it, by field. */
type BookErrors = Partial<
  Record<Exclude<keyof BookDraft, "clientText" | "isAgreed" | "isNewContact" | "isTold" | "servicePrice">, string>
>;

interface BookContext {
  timeZone: string;
  /** Whose numbers need no code; undefined when every number does. */
  phoneCountry: PhoneCountry | undefined;
  services: readonly Service[];
  /** The lead it is for, instead of whoever is typed. */
  lead?: Pick<Intake, "email" | "id"> | undefined;
}

function startBooking(artist: string): BookDraft {
  return {
    clientText: "",
    client: undefined,
    isNewContact: false,
    name: "",
    phone: "",
    email: "",
    instagram: "",
    artist,
    service: "",
    serviceName: "",
    duration: NEW_SERVICE.duration,
    price: "",
    servicePrice: undefined,
    isAgreed: false,
    // oxlint-disable-next-line unicorn/no-null -- DateField's "no day"
    day: null,
    time: "",
    note: "",
    isTold: true,
  };
}

export type { BookContext, BookDraft, BookErrors };
export { startBooking };
