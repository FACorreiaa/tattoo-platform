import { useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";

import { styleGroupsQuery } from "@/features/styles/groupsQueries.ts";
import type { StyleGroup } from "@/features/styles/groupsQueries.ts";
import type { Style } from "@/features/styles/stylesQueries.ts";

import type { Post } from "./portfolioQueries.ts";
import { tagIdsToSend } from "./postForm.ts";

interface PostTags {
  /** The studio's post groups, archived values included; undefined until they arrive (or when they cannot). */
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
 * Until they are known no tags are sent.
 */
function usePostTags(studioSlug: string, post: Post | undefined): PostTags {
  const [chosen, setChosen] = useState<string[]>(() => post?.styleIds ?? []);
  const { data, isError } = useQuery(styleGroupsQuery(studioSlug));
  return useMemo(
    () => ({
      groups: data?.items.filter((group) => group.target === "post"),
      ungrouped: data?.ungrouped ?? [],
      // A failed re-read keeps the groups already on screen.
      failed: isError && data === undefined,
      chosen,
      choose: setChosen,
      toSend: tagIdsToSend(chosen, data),
    }),
    [chosen, data, isError],
  );
}

export type { PostTags };
export { usePostTags };
