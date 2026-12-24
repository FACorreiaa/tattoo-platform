import type { components } from "@tp/api-client";

import type { PhoneCountry } from "@/features/intake/contact.ts";
import type { Visitor } from "@/features/visitor/getVisitor.ts";
import { getVisitor } from "@/features/visitor/getVisitor.ts";
import { apiClient } from "@/lib/api.ts";

type PublicBooking = components["schemas"]["PublicBooking"];
type PublicService = components["schemas"]["PublicService"];
type BookingRequest = components["schemas"]["BookingRequest"];

const NOT_FOUND = 404;
const SERVER_ERROR = 500;
const GIVE_UP_MS = 60_000;

/** Gives up on what holds the page: the browser alone may wait for minutes. */
function inTime(): AbortSignal {
  return AbortSignal.timeout(GIVE_UP_MS);
}

/** `GET /public/studios/{slug}/booking`: undefined when it could not be read. */
async function getOffer(slug: string): Promise<PublicBooking | undefined> {
  try {
    const { data } = await apiClient.GET("/public/studios/{slug}/booking", {
      params: { path: { slug } },
      signal: inTime(),
    });
    return data;
  } catch {
    return undefined;
  }
}

/** Whether a visitor can ask for a time at all. `open` is only the studio's setting: with no artist there is no time. */
function takesBookings({ open, artists }: PublicBooking): boolean {
  return open && artists.length > 0;
}

/** The studio around the form: its name, its privacy text, whose phone numbers need no code, and who is asking. */
interface FormStudio {
  slug: string;
  name: string;
  privacyText: string | undefined;
  phoneCountry: PhoneCountry | undefined;
  visitor: Visitor;
}

type FormAnswer =
  | { kind: "ready"; offer: PublicBooking; studio: FormStudio }
  | { kind: "missing" }
  | { kind: "failed" };

/** What the form needs to open. What the form says of the studio comes with its intake, as it does there. */
async function loadForm(slug: string): Promise<FormAnswer> {
  const params = { path: { slug } };
  const signal = inTime();
  try {
    const [offer, intake, visitor] = await Promise.all([
      apiClient.GET("/public/studios/{slug}/booking", { params, signal }),
      apiClient.GET("/public/studios/{slug}/intake", { params, signal }),
      getVisitor(slug, signal),
    ]);
    if (offer.response.status === NOT_FOUND) {
      return { kind: "missing" };
    }
    if (offer.data === undefined || intake.data === undefined) {
      return { kind: "failed" };
    }
    const { studioName: name, privacyText, phoneCountry } = intake.data;
    return { kind: "ready", offer: offer.data, studio: { slug, name, privacyText, phoneCountry, visitor } };
  } catch {
    return { kind: "failed" };
  }
}

interface SlotsQuestion {
  slug: string;
  serviceId: string;
  artistId: string;
}

/** The free starts, or the API's error `code`; "failed" when there was none. */
type SlotsAnswer = { slots: readonly string[] } | { code: string };

/** The free starts on `days` days from the day `from`, in the studio's calendar. */
async function getSlots(
  { slug, serviceId, artistId }: SlotsQuestion,
  { from, days }: { from: string; days: number },
): Promise<SlotsAnswer> {
  try {
    const { data, error } = await apiClient.GET("/public/studios/{slug}/booking/slots", {
      params: { path: { slug }, query: { serviceId, artistId, from, days } },
      signal: inTime(),
    });
    return data === undefined ? { code: error?.code ?? "failed" } : { slots: data.slots };
  } catch {
    return { code: "failed" };
  }
}

/**
 * The studio has the request, or the API's refusal; "unknown" when nothing says whether it was stored: no answer, or
 * a server error.
 */
type RequestAnswer =
  | { kind: "stored"; token: string; expiresAt: string }
  | { kind: "refused"; code: string }
  | { kind: "unknown" };

/** `POST /public/studios/{slug}/bookings`. Never sent twice by itself: each stored request holds a time. */
async function requestBooking(slug: string, body: BookingRequest): Promise<RequestAnswer> {
  try {
    const { data, error, response } = await apiClient.POST("/public/studios/{slug}/bookings", {
      params: { path: { slug } },
      body,
      signal: inTime(),
    });
    if (data !== undefined) {
      return { kind: "stored", token: data.token, expiresAt: data.expiresAt };
    }
    return response.status >= SERVER_ERROR || error?.code === undefined
      ? { kind: "unknown" }
      : { kind: "refused", code: error.code };
  } catch {
    return { kind: "unknown" };
  }
}

export type { BookingRequest, FormAnswer, FormStudio, PublicBooking, PublicService, RequestAnswer, SlotsQuestion };
export { getOffer, getSlots, loadForm, requestBooking, takesBookings };
