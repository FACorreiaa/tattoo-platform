import { WEEKDAYS, ZONES } from "@/lib/intakeTerms.ts";

import type { IntakeAnswers, YesNo } from "./answers.ts";
import { NO_ANSWERS, SIDES, SOURCES, VIEWS } from "./answers.ts";

/** What the browser keeps of an intake: the answers, the session's token and the ids of the images sent. */
interface IntakeDraft extends IntakeAnswers {
  /** The draft's name, from its first change on: tabs opened on one draft have one request between them. */
  id?: string | undefined;
  token?: string | undefined;
  /** When the session of `token` ends, as the API said it. */
  expiresAt?: string | undefined;
  /** The last submit with `token` has had no answer: the studio may have the lead. */
  unanswered?: boolean | undefined;
  /** Media ids, never image data. */
  references: readonly string[];
  /** How many images were on their way, or had failed: they are gone when the page is left. */
  unsent?: number | undefined;
}

const EMPTY_DRAFT: IntakeDraft = { ...NO_ANSWERS, references: [] };
const DRAFT_KEY_PREFIX = "tp-intake:";
/** The `id`s of the drafts sent to a studio. */
const SENT_KEY_PREFIX = "tp-intake-sent:";
/** More than anyone sends while an older tab is still open. */
const MAX_SENT = 10;
/** A draft lives as long as its session: 7 days, counted from the last change. */
const DRAFT_MS = 604_800_000;
const YES_NO: readonly YesNo[] = ["yes", "no"];

function isRecord(value: unknown): value is Readonly<Record<string, unknown>> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function oneOf<Value extends string>(allowed: readonly Value[], value: unknown): "" | Value {
  return allowed.find((candidate) => candidate === value) ?? "";
}

function textOf(value: unknown): string {
  return typeof value === "string" ? value : "";
}

/** The draft in a stored value: only what the form offers, whatever an older version, or a person, wrote. */
function draftOf(stored: Readonly<Record<string, unknown>>): IntakeDraft {
  const days = stored["preferredDays"];
  const { references } = stored;
  const minimum = stored["minimumSeen"];
  const { unsent } = stored;
  const name = textOf(stored["id"]);
  const token = textOf(stored["token"]);
  const expiresAt = textOf(stored["expiresAt"]);
  return {
    styleId: textOf(stored["styleId"]),
    stylePick: textOf(stored["stylePick"]),
    source: oneOf(SOURCES, stored["source"]),
    referrerName: textOf(stored["referrerName"]),
    firstTattoo: oneOf(YES_NO, stored["firstTattoo"]),
    coverUp: oneOf(YES_NO, stored["coverUp"]),
    idea: textOf(stored["idea"]),
    view: oneOf(VIEWS, stored["view"]),
    zone: oneOf(ZONES, stored["zone"]),
    side: oneOf(SIDES, stored["side"]),
    widthCm: textOf(stored["widthCm"]),
    heightCm: textOf(stored["heightCm"]),
    minimumSeen: typeof minimum === "number" ? minimum : 0,
    budget: textOf(stored["budget"]),
    budgetEuros: textOf(stored["budgetEuros"]),
    notKnown: stored["notKnown"] === true,
    name: textOf(stored["name"]),
    phone: textOf(stored["phone"]),
    instagram: textOf(stored["instagram"]),
    email: textOf(stored["email"]),
    preferredDays: Array.isArray(days) ? WEEKDAYS.filter((day) => days.includes(day)) : [],
    availabilityNote: textOf(stored["availabilityNote"]),
    ...(name === "" ? {} : { id: name }),
    ...(token === "" ? {} : { token }),
    ...(expiresAt === "" ? {} : { expiresAt }),
    ...(stored["unanswered"] === true ? { unanswered: true } : {}),
    references: Array.isArray(references) ? references.filter((id): id is string => typeof id === "string") : [],
    ...(typeof unsent === "number" ? { unsent } : {}),
  };
}

function forgetDraft(slug: string): void {
  try {
    localStorage.removeItem(`${DRAFT_KEY_PREFIX}${slug}`);
  } catch {
    // No storage (a locked-down browser): there is nothing to forget.
  }
}

/** The studio's draft from an earlier visit; empty when there is none, it is unreadable or it is too old. */
function readDraft(slug: string): IntakeDraft {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(`${DRAFT_KEY_PREFIX}${slug}`) ?? "0");
    if (isRecord(stored) && typeof stored["savedAt"] === "number" && isRecord(stored["draft"])) {
      if (Date.now() - stored["savedAt"] <= DRAFT_MS) {
        // One from before drafts had names: every tab gives it the same.
        return { id: `saved-${stored["savedAt"]}`, ...draftOf(stored["draft"]) };
      }
      forgetDraft(slug);
    }
  } catch {
    // Unreadable, or no storage: the visitor starts afresh.
  }
  return EMPTY_DRAFT;
}

function writeDraft(slug: string, draft: IntakeDraft): void {
  try {
    localStorage.setItem(`${DRAFT_KEY_PREFIX}${slug}`, JSON.stringify({ savedAt: Date.now(), draft }));
  } catch {
    // No storage, or it is full: the form works from memory, for this visit only.
  }
}

/** Forgets the draft `id`. Another one in its place is a later request's, and stays. */
function forgetOwnDraft(slug: string, id: string | undefined): void {
  if (readDraft(slug).id === id) {
    forgetDraft(slug);
  }
}

/**
 * `draft` with the session another tab started for it, so that the API sees one request, and whether that tab's
 * submit went unanswered. A session of its own stays.
 */
function withSharedSession(slug: string, draft: IntakeDraft): IntakeDraft {
  const { id, token, expiresAt, unanswered } = readDraft(slug);
  const isShared = id !== undefined && id === draft.id && token !== undefined && (draft.token ?? token) === token;
  return isShared ? { ...draft, token, expiresAt, unanswered: draft.unanswered ?? unanswered } : draft;
}

/** The names of the drafts last sent to a studio, latest first. */
function sentDrafts(slug: string): readonly unknown[] {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(`${SENT_KEY_PREFIX}${slug}`) ?? "[]");
    return Array.isArray(stored) ? stored : [];
  } catch {
    // Unreadable, or no storage: then the tabs share no draft either.
    return [];
  }
}

/** Leaves word for the browser's other tabs that the draft `id` was sent. */
function markSent(slug: string, id: string): void {
  const names = [id, ...sentDrafts(slug).filter((name) => name !== id)].slice(0, MAX_SENT);
  try {
    localStorage.setItem(`${SENT_KEY_PREFIX}${slug}`, JSON.stringify(names));
  } catch {
    // No storage, or it is full.
  }
}

/** Whether a tab of this browser sent the draft `id`. */
function wasSent(slug: string, id: string | undefined): boolean {
  return id !== undefined && sentDrafts(slug).includes(id);
}

export type { IntakeDraft };
export { EMPTY_DRAFT, forgetDraft, forgetOwnDraft, markSent, readDraft, wasSent, withSharedSession, writeDraft };
