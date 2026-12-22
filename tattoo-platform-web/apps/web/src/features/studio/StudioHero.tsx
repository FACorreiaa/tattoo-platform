import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";

import type { PublicImage } from "./loadStudio.ts";
import { heroSizes } from "./publicImage.ts";
import { StudioImage } from "./StudioImage.tsx";

/** The logo's slot: 64 px tall, its width following its own shape up to a wide wordmark's. */
const LOGO_SIZES = "12rem";

/** The logo, beside the name it stands for, with the alt text the API gives it (the studio's name by default). */
function Logo({ logo }: { logo: PublicImage }): ReactElement {
  return (
    <StudioImage
      image={logo}
      sizes={LOGO_SIZES}
      load="eager"
      className="h-16 w-auto max-w-48 rounded-sm object-contain"
    />
  );
}

function StudioName({ name }: { name: string }): ReactElement {
  return (
    <h1 id="studio-name" className="font-serif text-4xl font-normal tracking-display text-balance md:text-5xl">
      {name}
    </h1>
  );
}

/** "Pedir orçamento", the page's one primary action: the way to the studio's intake form. */
function AskForQuote({ slug }: { slug: string }): ReactElement {
  const params = useMemo(() => ({ slug }), [slug]);
  return (
    // The primary Button's look (DESIGN.md section 8) as plain classes: `buttonStyles` would bring the button
    // and its variants into this page's first load.
    <Link
      to="/$slug/intake"
      params={params}
      className="inline-flex min-h-11 items-center justify-center rounded-md bg-primary px-4 text-base font-medium text-primary-foreground transition-colors duration-fast ease-out hover:bg-primary-hover active:bg-primary-pressed"
    >
      {m.intake_ask()}
    </Link>
  );
}

/**
 * The top of `/{slug}` (DESIGN.md sections 1, 6 and 9). With a cover: the photo edge to edge, the page's
 * largest paint, so loaded at once and first; the `background` fade at its foot carries the logo and the
 * name. Without one: the name on a `card` band, and no stand-in image.
 */
function StudioHero({
  slug,
  name,
  cover,
  logo,
}: {
  slug: string;
  name: string;
  cover?: PublicImage | undefined;
  logo?: PublicImage | undefined;
}): ReactElement {
  if (cover === undefined) {
    return (
      <div className="bg-card">
        <div className="mx-auto flex w-full max-w-page flex-col items-start gap-4 px-4 pt-24 pb-12 sm:px-6 lg:pt-32">
          {logo !== undefined && <Logo logo={logo} />}
          <StudioName name={name} />
          <AskForQuote slug={slug} />
        </div>
      </div>
    );
  }
  return (
    <div>
      <div className="relative">
        {/* The aspect classes are the crops heroSizes reckons with (publicImage.ts, HERO_CROPS). */}
        <StudioImage
          image={cover}
          sizes={heroSizes(cover)}
          load="first"
          className="aspect-4/5 w-full bg-card object-cover sm:aspect-video lg:aspect-21/9"
        />
        <div
          aria-hidden="true"
          className="absolute inset-x-0 bottom-0 h-1/2 bg-linear-to-t from-background to-transparent"
        />
      </div>
      {/* Pulled up into the fade, and at least as tall as the pull-up (min-h matches -mt at each width), so
          the bio after it never starts under the fade, however short the name. A short name sits at the
          fade's opaque foot; a long one grows down, below the photo. */}
      <div className="relative mx-auto -mt-24 flex min-h-24 w-full max-w-page flex-col items-start justify-end gap-4 px-4 sm:px-6 lg:-mt-32 lg:min-h-32">
        {logo !== undefined && <Logo logo={logo} />}
        <StudioName name={name} />
        <AskForQuote slug={slug} />
      </div>
    </div>
  );
}

export { StudioHero };
