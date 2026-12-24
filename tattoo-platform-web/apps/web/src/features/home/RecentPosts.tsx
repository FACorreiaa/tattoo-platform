import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";

import { PostStrip } from "./PostStrip.tsx";

/**
 * The six newest published posts (a guest's, their own), each opening the post in the
 * console, and "Nova publicação", the home's one primary action. Nothing published yet: one sentence.
 */
function RecentPosts({ studioSlug }: { studioSlug: string }): ReactElement {
  return (
    <section aria-labelledby="recent-title" className="flex flex-col gap-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h2 id="recent-title" className="text-xl font-semibold">
          {m.home_recent_title()}
        </h2>
        <Link
          to="/app/portfolio/new"
          className={linkButtonStyles("primary", "max-w-full py-1 text-center whitespace-normal")}
        >
          {m.portfolio_new()}
        </Link>
      </div>
      <PostStrip studioSlug={studioSlug} />
    </section>
  );
}

export { RecentPosts };
