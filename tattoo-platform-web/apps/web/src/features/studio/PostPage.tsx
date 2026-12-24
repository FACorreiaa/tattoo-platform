import type { ReactElement } from "react";
import { useEffect } from "react";

import { beacon } from "@/features/visitor/beacon.ts";
import { PublicFooter } from "@/features/visitor/PublicFooter.tsx";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { MAIN_ID } from "@/ui/mainId.ts";

import { BackToStudio } from "./BackToStudio.tsx";
import type { PublicPost, PublicStudio } from "./loadStudio.ts";
import { PostImages } from "./PostImages.tsx";
import { PostTags } from "./PostTags.tsx";

/**
 * `/{slug}/p/{postId}`: one post. Every image at the column's full width, in the artist's order and
 * uncropped, then the title in the display face, the caption with its line breaks, the credit, and the
 * way back to the studio.
 */
function PostPage({ studio, post }: { studio: PublicStudio; post: PublicPost }): ReactElement {
  useDocumentTitle(
    post.title === undefined ? studio.name : m.post_document_title({ title: post.title, studio: studio.name }),
  );
  // A view of the post, and so of each of its styles. The API decides whose it is.
  useEffect(() => {
    beacon(studio.slug, { kind: "post_view", postId: post.id });
  }, [studio.slug, post.id]);
  return (
    <div className="flex min-h-dvh flex-col bg-background text-foreground">
      <main id={MAIN_ID} className="flex-1">
        <article className="mx-auto flex w-full max-w-(--container-prose) flex-col gap-8 sm:pt-8">
          <PostImages images={post.images} />
          <div className="flex flex-col gap-4 px-4 sm:px-0">
            {post.title === undefined ? (
              <h1 className="sr-only">{m.post_untitled({ studio: studio.name })}</h1>
            ) : (
              <h1 className="font-serif text-3xl font-medium tracking-display text-balance">{post.title}</h1>
            )}
            <PostTags slug={studio.slug} tags={post.styles} />
            {post.caption !== "" && (
              <p className="max-w-(--container-prose) text-base whitespace-pre-line">{post.caption}</p>
            )}
            {post.credit !== undefined && (
              <p className="text-sm text-muted-foreground">{m.post_credit({ credit: post.credit })}</p>
            )}
            <BackToStudio studio={studio} />
          </div>
        </article>
      </main>
      <PublicFooter slug={studio.slug} studio={studio.name} />
    </div>
  );
}

export { PostPage };
