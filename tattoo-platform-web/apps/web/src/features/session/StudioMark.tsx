import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { profileQuery } from "@/features/profile/profileQueries.ts";
import { cn } from "@/lib/cn.ts";

import { standing } from "./activeSession.ts";
import { initials } from "./initials.ts";
import type { ActiveSession } from "./RequireSession.tsx";

const BOX = "size-9 shrink-0 rounded-md";

/**
 * The studio's logo beside its name, or its initials when it has none. Decorative: the name always stands next
 * to it. The profile is the staff's to read, and a server without uploads (ruling T26) has no images to serve: then
 * it is the initials, and nothing is asked for.
 */
function StudioMark({ session }: { session: ActiveSession }): ReactElement {
  const { me, studio } = session;
  const { role } = standing(session);
  const mayAsk = me.uploadsAvailable && role !== undefined && role !== "guest";
  const { data, isLoading } = useQuery({ ...profileQuery(studio.slug), enabled: mayAsk });
  const logo = data?.logo?.sources[0];
  if (logo !== undefined) {
    return <img src={logo.url} alt="" width={logo.width} height={logo.height} className={cn(BOX, "object-cover")} />;
  }
  // While the profile loads, an empty box: initials that turn into a logo would flicker on every visit.
  return (
    <span
      aria-hidden="true"
      className={cn(
        BOX,
        "flex items-center justify-center text-sm font-semibold",
        isLoading ? "bg-muted" : "bg-foreground text-background",
      )}
    >
      {isLoading ? undefined : initials(studio.name)}
    </span>
  );
}

export { StudioMark };
