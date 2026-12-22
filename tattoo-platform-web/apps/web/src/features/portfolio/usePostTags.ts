import { useMemo, useState } from "react";

import type { StyleGroup } from "@/features/styles/groupsQueries.ts";
import type { Style } from "@/features/styles/stylesQueries.ts";

import type { Post } from "./portfolioQueries.ts";
import { tagIdsToSend } from "./postForm.ts";
import { useStyleCatalogue } from "./useStyleCatalogue.ts";

interface PostTags {
  /** The studio's post groups, archived values included; undefined while the groups are not known. */
  groups: StyleGroup[] | undefined;
  /** The values in no group. */
  ungrouped: Style[];
  failed: boolean;
  chosen: string[];
  choose: (ids: string[]) => void;
  /** The tags to send with the post (`tagIdsToSend`), or undefined to leave them alone. */
  toSend: string[] | undefined;
}

/**
 * The post's tags as the artist edits them, over the studio's groups, which guest artists can read too.
 * Until those are known (`useStyleCatalogue`) no tags are sent.
 */
function usePostTags(studioSlug: string, post: Post | undefined): PostTags {
  const [chosen, setChosen] = useState<string[]>(() => post?.styleIds ?? []);
  const { catalogue, failed } = useStyleCatalogue(studioSlug, post);
  return useMemo(
    () => ({
      groups: catalogue?.items.filter((group) => group.target === "post"),
      ungrouped: catalogue?.ungrouped ?? [],
      failed,
      chosen,
      choose: setChosen,
      toSend: tagIdsToSend(chosen, catalogue),
    }),
    [catalogue, chosen, failed],
  );
}

export type { PostTags };
export { usePostTags };
