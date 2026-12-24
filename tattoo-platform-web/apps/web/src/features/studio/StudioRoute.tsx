import type { ReactElement } from "react";

import { MessagePage } from "@/features/public/MessagePage.tsx";
import { m } from "@/paraglide/messages.js";

import type { StudioPageLookup } from "./loadStudio.ts";
import { StudioPage } from "./StudioPage.tsx";

/** The loader's answer: the studio with its first posts, or a localized "not found" for an unknown slug. */
function StudioRoute({ lookup }: { lookup: StudioPageLookup }): ReactElement {
  if (!lookup.found) {
    return <MessagePage title={m.studio_not_found_title()} body={m.studio_not_found_body()} />;
  }
  return <StudioPage studio={lookup.studio} posts={lookup.posts} failure={lookup.failure} />;
}

export { StudioRoute };
