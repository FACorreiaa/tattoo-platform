import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { lazy, Suspense, useEffect, useMemo } from "react";

import { MessagePage } from "@/features/public/MessagePage.tsx";
import { Preferences } from "@/features/theme/Preferences.tsx";
import { beacon } from "@/features/visitor/beacon.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { MAIN_ID } from "@/ui/mainId.ts";

import type { PostPageLookup, PublicPost, PublicStudio } from "./loadStudio.ts";
import { StudioImage } from "./StudioImage.tsx";

// The visitor's part of the footer (the consent notice, "Deixar de partilhar"), in its own chunk: it asks
// who the visitor is after the page has painted, and costs the first load nothing but this stub.
const VisitorFooter = lazy(async () => {
  const module = await import("@/features/visitor/VisitorFooter.tsx");
  return { default: module.VisitorFooter };
});

/** The post's column: the prose measure from `sm` up, the full phone width below it. */
const IMAGE_SIZES = "(min-width: 42rem) 42rem, 100vw";

/** A 20 px, 1.5 px-stroke arrow pointing back, in `currentColor` (DESIGN.md section 7). */
function BackArrow(): ReactElement {
  return (
    <svg
      aria-hidden="true"
      className="size-5 shrink-0"
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
      viewBox="0 0 20 20"
    >
      <path d="M16.25 10H3.75M8.75 5 3.75 10l5 5" />
    </svg>
  );
}

/** "Voltar a {studio}": a text link in the ink, 44 px tall. */
function BackToStudio({ studio }: { studio: PublicStudio }): ReactElement {
  const params = useMemo(() => ({ slug: studio.slug }), [studio.slug]);
  return (
    <Link
      to="/$slug"
      params={params}
      className="inline-flex min-h-11 items-center gap-2 self-start text-base text-primary-text underline decoration-1 underline-offset-4"
    >
      <BackArrow />
      {m.post_back({ studio: studio.name })}
    </Link>
  );
}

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
          <div className="flex flex-col gap-2 sm:gap-4">
            {post.images.map((image, index) => (
              <StudioImage
                key={image.sources[0]?.url ?? index}
                image={image}
                sizes={IMAGE_SIZES}
                // The first image is the page's largest paint; the rest wait until they are near.
                load={index === 0 ? "first" : "lazy"}
                className="h-auto w-full bg-card sm:rounded-sm"
              />
            ))}
          </div>
          <div className="flex flex-col gap-4 px-4 sm:px-0">
            {post.title === undefined ? (
              <h1 className="sr-only">{m.post_untitled({ studio: studio.name })}</h1>
            ) : (
              <h1 className="font-serif text-3xl font-medium tracking-display text-balance">{post.title}</h1>
            )}
            {post.styles.length > 0 && (
              <ul
                aria-label={m.post_styles_public()}
                className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted-foreground"
              >
                {post.styles.map((style) => (
                  <li key={style.id}>{style.name}</li>
                ))}
              </ul>
            )}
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
