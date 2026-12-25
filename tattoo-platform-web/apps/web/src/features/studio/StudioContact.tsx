import type { ReactElement } from "react";

import { AskLink } from "./AskLink.tsx";
import type { PublicStudio } from "./loadStudio.ts";
import { StudioLinks } from "./StudioLinks.tsx";

/**
 * The studio's part of the footer: whose page this is, how to reach them, and "Pedir orçamento" once more, never in
 * the ink. `hasFootBar` for a page that already has it at a phone's foot.
 */
function StudioContact({
  studio: { slug, name, profile },
  hasFootBar = false,
}: {
  studio: Pick<PublicStudio, "name" | "profile" | "slug">;
  hasFootBar?: boolean;
}): ReactElement {
  return (
    <div className="flex w-full flex-col items-start gap-6 border-t border-border pt-12 sm:flex-row sm:items-center sm:justify-between">
      <div className="flex min-w-0 flex-col gap-2">
        <p className="font-serif text-2xl font-medium tracking-display wrap-anywhere">{name}</p>
        <StudioLinks links={profile.links} />
      </div>
      <AskLink
        slug={slug}
        look="ghost"
        className={`min-h-11 shrink-0 px-4 ${hasFootBar ? "hidden sm:inline-flex" : "inline-flex"}`}
      />
    </div>
  );
}

export { StudioContact };
