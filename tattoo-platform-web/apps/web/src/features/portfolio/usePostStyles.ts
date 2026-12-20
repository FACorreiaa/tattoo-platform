import { useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";

import type { Post, PublicStyle } from "./portfolioQueries.ts";
import { publicStylesQuery } from "./portfolioQueries.ts";
import { styleIdsToSend } from "./postForm.ts";

interface PostStyles {
  /** The studio's active styles; undefined until the list arrives (or when it cannot). */
  listed: PublicStyle[] | undefined;
  failed: boolean;
  chosen: string[];
  choose: (ids: string[]) => void;
  /** The tags to send with the post: the chosen ones the studio still lists, or undefined to leave them alone. */
  toSend: string[] | undefined;
}

/**
 * The post's style tags as the artist edits them. The list is `listPublicStyles`, open to everyone, because
 * guest artists post and the staff list is not theirs. Until it is known no tags are sent.
 */
function usePostStyles(studioSlug: string, post: Post | undefined): PostStyles {
  const [chosen, setChosen] = useState<string[]>(() => post?.styleIds ?? []);
  const styles = useQuery(publicStylesQuery(studioSlug));
  const toSend = useMemo(() => styleIdsToSend(chosen, styles.data), [chosen, styles.data]);
  return { listed: styles.data, failed: styles.isError, chosen, choose: setChosen, toSend };
}

export type { PostStyles };
export { usePostStyles };
