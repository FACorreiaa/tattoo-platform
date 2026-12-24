import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";

import { heroBox } from "./heroBox.ts";
import type { PublicImage, PublicProfile } from "./loadStudio.ts";
import { heroSizes } from "./publicImage.ts";
import { StudioImage } from "./StudioImage.tsx";
import { StudioLinks } from "./StudioLinks.tsx";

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

/** A word longer than this does not fit a phone's width at `text-5xl`. */
const LONG_WORD = 10;
/** A name longer than this, at the largest sizes, pushes the bio and the button off the first screen. */
const LONG_NAME = 32;

/**
 * The studio's name, as large as its length and its longest word allow. `text-name` follows the phone's width,
 * so a short word stays whole at twice the text size too.
 */
function StudioName({ name, wide }: { name: string; wide: string }): ReactElement {
  const long = name.length > LONG_NAME || name.split(/\s+/u).some((word) => word.length > LONG_WORD);
  return (
    <h1
      id="studio-name"
      className={`max-w-full font-serif text-name font-medium tracking-display text-balance break-words sm:text-5xl ${long ? "" : wide}`}
    >
      {name}
    </h1>
  );
}

/**
 * "Pedir orçamento", the page's one primary action: the way to the studio's intake form. On a phone it stays
 * at the foot of the screen, under the thumb; `data-foot-bar` keeps what has focus clear of it (base.css), and
 * the page leaves room for it below its footer. The visitor's consent notice covers it until it is answered.
 */
function AskForQuote({ slug }: { slug: string }): ReactElement {
  const params = useMemo(() => ({ slug }), [slug]);
  return (
    <div
      data-foot-bar=""
      className="max-sm:fixed max-sm:inset-x-0 max-sm:bottom-0 max-sm:z-10 max-sm:border-t max-sm:border-border max-sm:bg-background max-sm:p-4 max-sm:pb-(--foot-gap)"
    >
      {/* The primary Button's look (DESIGN.md section 8) as plain classes: `buttonStyles` would bring the
          button and its variants into this page's first load. */}
      <Link
        to="/$slug/intake"
        params={params}
        className="inline-flex min-h-12 w-full items-center justify-center rounded-md bg-primary px-6 py-1 text-center text-base font-medium text-primary-foreground transition duration-fast ease-out hover:bg-primary-hover active:bg-primary-pressed motion-safe:active:scale-98 sm:w-auto"
      >
        {m.intake_ask()}
      </Link>
    </div>
  );
}

/** What the studio says about itself, under its name. */
function About({ bio }: { bio: string }): ReactElement | undefined {
  return bio === "" ? undefined : <p className="max-w-(--container-prose) text-lg whitespace-pre-line">{bio}</p>;
}

/**
 * The top of `/{slug}` (DESIGN.md sections 1, 6 and 9). With a cover (the studio's own, else its newest
 * photo: the API decides): the page's largest paint, so loaded at once and first. On a phone it runs edge to
 * edge and the `background` fade at its foot carries the logo and the name; from `lg` it is uncropped, with
 * the name beside it. Without one: an `inverse` band, and no stand-in image.
 */
function StudioHero({ slug, name, profile }: { slug: string; name: string; profile: PublicProfile }): ReactElement {
  const { bio, links, cover, logo } = profile;
  const box = useMemo(() => (cover === undefined ? undefined : heroBox(cover)), [cover]);
  if (cover === undefined) {
    return (
      <div className="bg-inverse text-inverse-foreground">
        <div className="mx-auto flex min-h-(--hero-band-height) w-full max-w-page flex-col items-start justify-end gap-6 px-4 pt-24 pb-12 sm:px-6 lg:pb-16">
          {logo !== undefined && <Logo logo={logo} />}
          <StudioName name={name} wide="lg:text-6xl" />
          <About bio={bio} />
          <AskForQuote slug={slug} />
          <StudioLinks links={links} inverse />
        </div>
      </div>
    );
  }
  return (
    <div className="lg:flex">
      <div className="relative lg:shrink-0">
        {/* The aspect classes are the crops heroSizes reckons with (publicImage.ts), and the
            variables are heroBox's (heroBox.ts). */}
        <StudioImage
          image={cover}
          sizes={heroSizes(cover)}
          load="first"
          style={box}
          className="aspect-4/5 w-full bg-card object-cover sm:aspect-video lg:aspect-(--hero-ratio) lg:w-(--hero-width)"
        />
        <div
          aria-hidden="true"
          className="absolute inset-x-0 bottom-0 h-1/2 bg-linear-to-t from-background to-transparent lg:hidden"
        />
      </div>
      {/* Below `lg`, pulled up into the fade, and at least as tall as the pull-up (min-h matches -mt), so what
          comes after the name never starts under the fade, however short the name. A short name sits at the
          fade's opaque foot; a long one grows down, below the photo. */}
      <div className="relative flex min-w-0 flex-col gap-6 px-4 sm:px-6 lg:flex-1 lg:justify-end lg:px-12 lg:py-12">
        <div className="-mt-24 flex min-h-24 flex-col items-start justify-end gap-4 lg:mt-0 lg:min-h-0">
          {logo !== undefined && <Logo logo={logo} />}
          <StudioName name={name} wide="xl:text-6xl" />
        </div>
        <About bio={bio} />
        <AskForQuote slug={slug} />
        <StudioLinks links={links} />
      </div>
    </div>
  );
}

export { StudioHero };
