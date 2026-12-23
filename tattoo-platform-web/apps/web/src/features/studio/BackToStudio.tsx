import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";

import type { PublicStudio } from "./loadStudio.ts";

/** A 20 px, 1.5 px-stroke arrow pointing back, in `currentColor` (DESIGN.md section 7). */
function BackArrow(): ReactElement {
  return (
    <svg
      aria-hidden="true"
      className="size-5 shrink-0"
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
      viewBox="0 0 20 20"
    >
      <path d="M16.25 10H3.75M8.75 5 3.75 10l5 5" />
    </svg>
  );
}

/** "Voltar a {studio}": a text link in the ink, 44 px tall. */
function BackToStudio({ studio }: { studio: Pick<PublicStudio, "name" | "slug"> }): ReactElement {
  const params = useMemo(() => ({ slug: studio.slug }), [studio.slug]);
  return (
    <Link
      to="/$slug"
      params={params}
      className="inline-flex min-h-11 items-center gap-2 self-start text-base text-primary-text underline decoration-1 underline-offset-4"
    >
      <BackArrow />
      {m.post_back({ studio: studio.name })}
    </Link>
  );
}

export { BackToStudio };
