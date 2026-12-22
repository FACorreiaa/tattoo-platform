import type { components } from "@tp/api-client";

type BodyView = components["schemas"]["BodyView"];
type Zone = components["schemas"]["Zone"];
type BodySide = components["schemas"]["BodySide"];
type Source = components["schemas"]["ClientSource"];
type Weekday = components["schemas"]["Weekday"];
/** A yes or no question; "" while it is not answered. */
type YesNo = "" | "yes" | "no";

const SOURCES: readonly Source[] = ["instagram", "referral", "walk_in", "website", "event", "other"];
const VIEWS: readonly BodyView[] = ["front", "back", "left", "right"];
/** In the contract's order, head to foot. */
const ZONES: readonly Zone[] = [
  "head_neck",
  "chest",
  "stomach",
  "ribs",
  "upper_back",
  "lower_back",
  "shoulder",
  "upper_arm",
  "forearm",
  "hand",
  "fingers",
  "hip",
  "thigh",
  "calf",
  "ankle_foot",
  "other",
];
const SIDES: readonly BodySide[] = ["left", "right", "center"];
const WEEKDAYS: readonly Weekday[] = ["mon", "tue", "wed", "thu", "fri", "sat", "sun"];

/** The budget answers that are not an amount on a chip. */
const BUDGET_UNSURE = "unsure";
const BUDGET_MORE = "more";

/** What the visitor answered, as the controls hold it: text as typed, "" while there is no answer. */
interface IntakeAnswers {
  /** The style the visitor said yes to; "" for none, or for "ainda não sei". */
  styleId: string;
  /** The style whose work they are looking at, kept so that coming back finds it. */
  stylePick: string;
  source: "" | Source;
  referrerName: string;
  firstTattoo: YesNo;
  coverUp: YesNo;
  idea: string;
  view: "" | BodyView;
  zone: "" | Zone;
  side: "" | BodySide;
  widthCm: string;
  heightCm: string;
  /** The minimum the visitor said they know, in cents: another minimum has to be confirmed again. */
  minimumSeen: number;
  /** A chip's amount in cents, `BUDGET_MORE` (then `budgetEuros`) or `BUDGET_UNSURE`. */
  budget: string;
  budgetEuros: string;
  /** Came by a personal link and said it is not theirs: the lead must not go to that client. */
  notKnown: boolean;
  name: string;
  phone: string;
  instagram: string;
  email: string;
  preferredDays: readonly Weekday[];
  availabilityNote: string;
}

const NO_ANSWERS: IntakeAnswers = {
  styleId: "",
  stylePick: "",
  source: "",
  referrerName: "",
  firstTattoo: "",
  coverUp: "",
  idea: "",
  view: "",
  zone: "",
  side: "",
  widthCm: "",
  heightCm: "",
  minimumSeen: 0,
  budget: "",
  budgetEuros: "",
  notKnown: false,
  name: "",
  phone: "",
  instagram: "",
  email: "",
  preferredDays: [],
  availabilityNote: "",
};

/** What a step's control reports: only the answers it changed. */
type AnswersPatch = Partial<IntakeAnswers>;

export type { AnswersPatch, BodySide, BodyView, IntakeAnswers, Source, Weekday, YesNo, Zone };
export { BUDGET_MORE, BUDGET_UNSURE, NO_ANSWERS, SIDES, SOURCES, VIEWS, WEEKDAYS, ZONES };
