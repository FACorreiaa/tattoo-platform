import { queryOptions } from "@tanstack/react-query";

import { fetchServices } from "@/features/agenda/serviceQueries.ts";
import { fetchRules } from "@/features/intakes/rulesQueries.ts";
import type { Post } from "@/features/portfolio/portfolioQueries.ts";
import type { StudioProfile } from "@/features/profile/profileQueries.ts";
import { retryOnlyFailures } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

/** A gallery with this many has a first screen of its own. */
const ENOUGH_POSTS = 6;

/** What only the checklist asks for. */
interface SetupFacts {
  hasService: boolean;
  /** The rules always have an answer, the API's defaults; only the studio itself can write this text. */
  hasPrivacyText: boolean;
}

async function fetchFacts(): Promise<SetupFacts> {
  const [services, rules] = await Promise.all([fetchServices(), fetchRules()]);
  return {
    hasService: services.some(({ archived }) => !archived),
    hasPrivacyText: (rules.privacyText ?? "") !== "",
  };
}

/**
 * Under a key of its own: the rules and the services have forms that must never start from the cache. Asked again
 * at every visit, so that a step just done is not still there.
 */
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function setupQuery(studioSlug: string) {
  return queryOptions({
    queryKey: ["setup", studioSlug],
    queryFn: fetchFacts,
    retry: retryOnlyFailures,
    staleTime: 0,
  });
}

interface SetupStep {
  key: string;
  label: string;
  to: "/app/portfolio" | "/app/services" | "/app/studio";
  isDone: boolean;
}

/** Everything a studio's page needs before its link goes into a bio, in the order it shows there. */
function setupSteps(profile: StudioProfile, posts: readonly Post[], facts: SetupFacts): SetupStep[] {
  const published = posts.filter(({ state }) => state === "published").length;
  return [
    { key: "cover", label: m.setup_cover(), to: "/app/studio", isDone: profile.cover !== undefined },
    { key: "logo", label: m.setup_logo(), to: "/app/studio", isDone: profile.logo !== undefined },
    { key: "bio", label: m.setup_bio(), to: "/app/studio", isDone: profile.bio !== "" },
    {
      key: "posts",
      label: m.setup_posts({ count: String(published) }),
      to: "/app/portfolio",
      isDone: published >= ENOUGH_POSTS,
    },
    { key: "service", label: m.setup_service(), to: "/app/services", isDone: facts.hasService },
    { key: "privacy", label: m.setup_privacy(), to: "/app/studio", isDone: facts.hasPrivacyText },
  ];
}

export type { SetupStep };
export { setupQuery, setupSteps };
