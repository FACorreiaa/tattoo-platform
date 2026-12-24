import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { TableCell, TableRow } from "@/components/ui/table.tsx";
import { postsQuery } from "@/features/portfolio/portfolioQueries.ts";
import { postName } from "@/features/portfolio/postName.ts";
import { m } from "@/paraglide/messages.js";

import type { TopPost, TopStyle } from "./overviewQueries.ts";
import { TopSection, ViewCells, ViewsTable } from "./TopSection.tsx";
import { useFirstRows } from "./useFirstRows.ts";

/** The ten most viewed styles of the last 90 days: views by known clients and by anyone else, apart. */
function TopStyles({ styles }: { styles: readonly TopStyle[] }): ReactElement {
  const rows = useFirstRows(styles);
  return (
    <TopSection id="insights-styles" title={m.insights_styles_title()} lead={m.insights_styles_lead()} rows={rows}>
      {styles.length === 0 ? (
        <p className="text-base text-muted-foreground">{m.insights_styles_empty()}</p>
      ) : (
        <ViewsTable subject={m.insights_col_style()}>
          {rows.shown.map((style) => (
            <TableRow key={style.styleId}>
              <TableCell className="break-words whitespace-normal">{style.name}</TableCell>
              <ViewCells views={style} />
            </TableRow>
          ))}
        </ViewsTable>
      )}
    </TopSection>
  );
}

interface PostRowProps {
  post: TopPost;
  /** The post's name; the API's title, the console's name for it, or "Sem título". */
  name: string;
  /** Whether the console has the post, so its name can lead there. */
  linked: boolean;
}

function PostRow({ post, name, linked }: PostRowProps): ReactElement {
  const params = useMemo(() => ({ postId: post.postId }), [post.postId]);
  return (
    <TableRow>
      <TableCell className="break-words whitespace-normal">
        {linked ? (
          <Link
            to="/app/portfolio/$postId"
            params={params}
            className="inline-flex min-h-11 items-center text-foreground underline underline-offset-4"
          >
            {name}
          </Link>
        ) : (
          name
        )}
      </TableCell>
      <ViewCells views={post} />
    </TableRow>
  );
}

interface TopPostsProps {
  studioSlug: string;
  posts: readonly TopPost[];
  /** Whether the console has a portfolio to link to (`Me.uploadsAvailable`). */
  canOpen: boolean;
}

/**
 * The ten most viewed posts of the last 90 days. A post's name links to it in the portfolio when the
 * console's own list (`listPosts`) has it: one deleted since, or a list that could not be read, shows the
 * name alone, never a link to a page that is not there. A post unpublished since is still in that list,
 * and its link leads to its editor.
 */
function TopPosts({ studioSlug, posts, canOpen }: TopPostsProps): ReactElement {
  const known = useQuery({ ...postsQuery(studioSlug), enabled: canOpen && posts.length > 0 });
  const rows = useFirstRows(posts);
  const byId = useMemo(() => new Map((known.data ?? []).map((post) => [post.id, post])), [known.data]);
  return (
    <TopSection id="insights-posts" title={m.insights_posts_title()} lead={m.insights_posts_lead()} rows={rows}>
      {posts.length === 0 ? (
        <p className="text-base text-muted-foreground">{m.insights_posts_empty()}</p>
      ) : (
        <ViewsTable subject={m.insights_col_post()}>
          {rows.shown.map((post) => {
            const found = byId.get(post.postId);
            const title = post.title?.trim() ?? "";
            const fallback = found === undefined ? m.portfolio_untitled() : postName(found);
            return (
              <PostRow
                key={post.postId}
                post={post}
                name={title === "" ? fallback : title}
                linked={found !== undefined}
              />
            );
          })}
        </ViewsTable>
      )}
    </TopSection>
  );
}

export { TopPosts, TopStyles };
