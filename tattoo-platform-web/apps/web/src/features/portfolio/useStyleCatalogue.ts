import { useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";

import type { StyleGroupList } from "@/features/styles/groupsQueries.ts";
import { styleGroupsQuery } from "@/features/styles/groupsQueries.ts";

import type { Post } from "./portfolioQueries.ts";
import { lacksSavedValues } from "./postForm.ts";

interface StyleCatalogue {
  /** The studio's groups; undefined while they are not known. */
  catalogue: StyleGroupList | undefined;
  /** They could not be read, or still lack what the post was saved with after being read again. */
  failed: boolean;
}

/**
 * The studio's groups as the post editor may rely on them. While they lack a tag or a Tipo the saved post
 * has, they are not known, so nothing is dropped from a save for being missing; they are read again, once
 * for the post.
 */
function useStyleCatalogue(studioSlug: string, post: Post | undefined): StyleCatalogue {
  const { data, isError, refetch } = useQuery(styleGroupsQuery(studioSlug));
  const [readAgainFor, setReadAgainFor] = useState<string>();
  const stale = data !== undefined && post !== undefined && lacksSavedValues(data, post);
  const postId = post?.id;
  const readAgain = postId !== undefined && readAgainFor === postId;
  useEffect(() => {
    if (!stale || readAgain || postId === undefined) {
      return;
    }
    const read = async (): Promise<void> => {
      // Both of the editor's users of the groups ask: the second joins the first's request.
      await refetch({ cancelRefetch: false });
      setReadAgainFor(postId);
    };
    void read();
  }, [postId, readAgain, refetch, stale]);
  return {
    catalogue: stale ? undefined : data,
    // A failed re-read of complete groups keeps them on screen.
    failed: stale ? readAgain : isError && data === undefined,
  };
}

export type { StyleCatalogue };
export { useStyleCatalogue };
