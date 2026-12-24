import { agenda, FLASH, OLD, session } from "@/features/agenda/agendaFixtures.ts";
import { page, summary } from "@/features/intakes/intakesFixtures.ts";
import type { Post } from "@/features/portfolio/portfolioQueries.ts";
import type { RenderedRoutes } from "@/testing/renderRoutes.tsx";
import { renderAsMember } from "@/testing/session.tsx";
import type { Routes, SeenRequest } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

import { HomePage } from "./HomePage.tsx";

const OK = 200;
const SIX = 6;
const REFUSED = 422;
const MOST_TO_CLOSE = 50;

/** `count` published posts and, with them, one draft that is never counted. */
function posts(count: number): Partial<Post>[] {
  const published = Array.from({ length: count }, (_unused, index) => ({
    id: `post-${index}`,
    title: `Trabalho ${index}`,
    state: "published" as const,
    publishedAt: `2027-01-0${index + 1}T10:00:00Z`,
    media: [],
  }));
  return [...published, { id: "draft", title: "Rascunho", state: "draft", media: [] }];
}

const IMAGE = { mediaId: "m", sources: [{ url: "/api/media/m/320.jpg", width: 320, height: 320 }], alt: "" };
const PROFILE = { name: "Estúdio Tinta Demo", bio: "Linha fina.", links: [], logo: IMAGE, cover: IMAGE };
const RULES = {
  excludedStyleIds: [],
  excludedZones: [],
  acceptsCoverUps: true,
  minSessionCents: 0,
  budgetOptionsCents: [],
  privacyText: "Guardamos o teu pedido.",
};

/** A studio with everything set up, no session today and nobody waiting. */
const READY: Routes = {
  "GET /agenda": json(OK, agenda()),
  "GET /intakes": json(OK, page([])),
  "GET /posts": json(OK, { items: posts(SIX) }),
  "GET /studio/profile": json(OK, PROFILE),
  "GET /agenda/services": json(OK, { items: [OLD, FLASH] }),
  "GET /intake/rules": json(OK, RULES),
  "GET /clients": json(OK, { items: [], total: 0 }),
};

/** A studio on its first day. Its rules are the API's own defaults: no privacy text. */
const NEW: Routes = {
  ...READY,
  "GET /posts": json(OK, { items: posts(2) }),
  "GET /studio/profile": json(OK, { name: PROFILE.name, bio: "", links: [] }),
  "GET /agenda/services": json(OK, { items: [OLD] }),
  "GET /intake/rules": json(OK, { ...RULES, privacyText: undefined }),
};

/** An answer that is not tried again, so a test need not wait. */
const REFUSAL = json(REFUSED, { code: "x", message: "x" });

const [ONE, TWO, THREE] = [session({ id: "a" }), session({ id: "b" }), session({ id: "c" })];
const WAITING = session({ id: "d", status: "requested" });
const FIFTY = Array.from({ length: MOST_TO_CLOSE }, (_unused, index) => session({ id: `s${index}` }));

/** Two sessions today, a booking request, three sessions to close and seven new requests. */
const BUSY: Routes = {
  ...READY,
  "GET /agenda": json(OK, agenda({ appointments: [ONE, TWO], requests: [WAITING], needsOutcome: [ONE, TWO, THREE] })),
  "GET /intakes": json(OK, page([summary("Ana")], { new: 7 })),
};

/** As many sessions to close as the API ever lists. */
const MANY_TO_CLOSE: Routes = { ...READY, "GET /agenda": json(OK, agenda({ needsOutcome: FIFTY })) };

interface OpenHome extends RenderedRoutes {
  seen: SeenRequest[];
}

/** The home, signed in as `role`, with those answers. */
function openHome(role: Parameters<typeof renderAsMember>[0], routes: Routes): OpenHome {
  const seen = stubApi(routes);
  return { ...renderAsMember(role, HomePage, "/app"), seen };
}

export { BUSY, MANY_TO_CLOSE, NEW, openHome, PROFILE, READY, REFUSAL };
