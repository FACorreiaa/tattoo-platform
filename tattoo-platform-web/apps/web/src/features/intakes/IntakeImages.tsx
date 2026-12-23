import type { ReactElement } from "react";

import { srcSetOf } from "@/features/portfolio/portfolioQueries.ts";
import { m } from "@/paraglide/messages.js";

import type { Intake, MediaRef } from "./intakeQueries.ts";

/** Two tiles across a phone, three across the card's wide column. */
const TILE_SIZES = "(min-width: 64rem) 14rem, (min-width: 40rem) 33vw, 50vw";

/** An image, cropped to a square: it opens whole, in its largest variant, in a new tab. */
function ImageTile({ image, name }: { image: MediaRef; name: string }): ReactElement | undefined {
  const [smallest] = image.sources;
  const largest = image.sources.at(-1);
  if (smallest === undefined || largest === undefined) {
    return undefined;
  }
  return (
    <li>
      <a href={largest.url} target="_blank" rel="noopener noreferrer" className="block rounded-sm">
        <img
          src={smallest.url}
          srcSet={srcSetOf(image.sources)}
          sizes={TILE_SIZES}
          width={image.width}
          height={image.height}
          alt={name}
          className="aspect-square w-full rounded-sm bg-card object-cover transition-opacity duration-fast ease-out hover:opacity-90"
        />
      </a>
    </li>
  );
}

/** An image that is not there to see, and why. */
function StateTile({ children }: { children: string }): ReactElement {
  return (
    <li className="flex aspect-square items-center justify-center rounded-sm bg-card p-3 text-center text-sm wrap-anywhere text-muted-foreground">
      {children}
    </li>
  );
}

function keysTo(count: number): readonly string[] {
  return Array.from({ length: count }, (_unused, index) => String(index));
}

/** The visitor's croqui, when there is one, then their references; nothing at all when they sent none. */
function IntakeImages({ intake }: { intake: Intake }): ReactElement | undefined {
  const { croqui, references, referencesProcessing, referencesFailed } = intake;
  if (croqui === undefined && references.length + referencesProcessing + referencesFailed === 0) {
    return undefined;
  }
  return (
    <section aria-labelledby="intake-images" className="flex flex-col gap-4">
      <h2 id="intake-images" className="text-xl font-semibold">
        {m.inbox_refs_title()}
      </h2>
      <ul className="grid grid-cols-2 gap-2 sm:grid-cols-3">
        {croqui === undefined ? undefined : <ImageTile image={croqui} name={m.inbox_croqui_name()} />}
        {references.map((image, index) => (
          <ImageTile key={image.mediaId} image={image} name={m.inbox_ref_name({ number: String(index + 1) })} />
        ))}
        {keysTo(referencesProcessing).map((key) => (
          <StateTile key={`processing-${key}`}>{m.inbox_ref_processing()}</StateTile>
        ))}
        {keysTo(referencesFailed).map((key) => (
          <StateTile key={`failed-${key}`}>{m.inbox_ref_failed()}</StateTile>
        ))}
      </ul>
    </section>
  );
}

export { IntakeImages };
