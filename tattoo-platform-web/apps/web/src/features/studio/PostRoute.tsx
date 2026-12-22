import type { ReactElement } from "react";

import { MessagePage } from "@/features/public/MessagePage.tsx";
import { m } from "@/paraglide/messages.js";

import { BackToStudio } from "./BackToStudio.tsx";
import type { PostPageLookup } from "./loadStudio.ts";
import { PostPage } from "./PostPage.tsx";

/** The loader's answer: the post, or "not found" (with the way back when the studio exists). */
function PostRoute({ lookup }: { lookup: PostPageLookup }): ReactElement {
  if (lookup.found) {
    return <PostPage studio={lookup.studio} post={lookup.post} />;
  }
  if (lookup.studio === undefined) {
    return <MessagePage title={m.studio_not_found_title()} body={m.studio_not_found_body()} />;
  }
  return (
    <MessagePage title={m.post_not_found_title()} body={m.post_not_found_body()}>
      <BackToStudio studio={lookup.studio} />
    </MessagePage>
  );
}

export { PostRoute };
