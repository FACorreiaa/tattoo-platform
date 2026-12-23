import { useCallback, useEffect, useState } from "react";

import { apiClient } from "@/lib/api.ts";

import type { Visitor } from "./getVisitor.ts";
import { getVisitor, UNKNOWN } from "./getVisitor.ts";

/** How a consent change went: stored, refused because the link names no one any more, or not sent. */
type ConsentAnswer = "ok" | "unknown" | "failed";

const NOT_FOUND = 404;

/** `POST /public/studios/{slug}/visitor/consent`: grants or withdraws the visitor's insights consent. */
async function setInsightsConsent(slug: string, granted: boolean): Promise<ConsentAnswer> {
  try {
    const { response } = await apiClient.POST("/public/studios/{slug}/visitor/consent", {
      params: { path: { slug } },
      body: { granted },
    });
    if (response.ok) {
      return "ok";
    }
    return response.status === NOT_FOUND ? "unknown" : "failed";
  } catch {
    return "failed";
  }
}

interface VisitorState {
  visitor: Visitor;
  /** A consent change is on its way. */
  pending: boolean;
  /** The last consent change did not go through. */
  failed: boolean;
  /** Grants (`true`) or withdraws (`false`) the consent; resolves to whether it was stored. */
  decide: (granted: boolean) => Promise<boolean>;
}

/**
 * The visitor of a studio's public page, asked for after the first paint (an effect) with the plain API
 * client: there is no QueryClient outside the console. Unknown until the answer comes, and for good
 * when it fails.
 */
function useVisitor(slug: string): VisitorState {
  const [answer, setAnswer] = useState<{ slug: string; visitor: Visitor }>();
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let live = true;
    const load = async (): Promise<void> => {
      const visitor = await getVisitor(slug);
      if (live) {
        setAnswer({ slug, visitor });
      }
    };
    void load();
    return () => {
      live = false;
    };
  }, [slug]);
  const decide = useCallback(
    async (granted: boolean) => {
      setPending(true);
      setFailed(false);
      const result = await setInsightsConsent(slug, granted);
      setPending(false);
      setFailed(result === "failed");
      if (result === "ok") {
        setAnswer((current) =>
          current === undefined
            ? current
            : { slug, visitor: { ...current.visitor, consent: granted ? "granted" : "withdrawn" } },
        );
      }
      if (result === "unknown") {
        // The link was revoked while the page was open: there is no one to ask any more.
        setAnswer({ slug, visitor: UNKNOWN });
      }
      return result === "ok";
    },
    [slug],
  );
  // An answer for another studio's slug (the page changed under the hook) is not this visitor.
  const visitor = answer?.slug === slug ? answer.visitor : UNKNOWN;
  return { visitor, pending, failed, decide };
}

export type { ConsentAnswer, VisitorState };
export { setInsightsConsent, useVisitor };
