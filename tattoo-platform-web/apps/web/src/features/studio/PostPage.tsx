import type { ReactElement } from "react";
import { lazy, Suspense, useEffect } from "react";

import { MessagePage } from "@/features/public/MessagePage.tsx";
import { Preferences } from "@/features/theme/Preferences.tsx";
import { beacon } from "@/features/visitor/beacon.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { MAIN_ID } from "@/ui/mainId.ts";

import type { PostPageLookup, PublicPost, PublicStudio } from "./loadStudio.ts";
import { PostImages } from "./PostImages.tsx";
import { BackToStudio, PostTags } from "./PostLinks.tsx";

// The visitor's part of the footer (the consent notice, "Deixar de partilhar"), in its own chunk: it asks
// who the visitor is after the page has painted, and costs the first load nothing but this stub.
const VisitorFooter = lazy(async () => {
  const module = await import("@/features/visitor/VisitorFooter.tsx");
  return { default: module.VisitorFooter };
});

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
      <footer className="mx-auto flex w-full max-w-page flex-wrap items-start justify-end gap-4 px-4 pt-24 pb-8 sm:px-6">
        <Suspense>
          <VisitorFooter slug={studio.slug} studio={studio.name} />
        </Suspense>
        <Preferences />
      </footer>
    </div>
  );
}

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
