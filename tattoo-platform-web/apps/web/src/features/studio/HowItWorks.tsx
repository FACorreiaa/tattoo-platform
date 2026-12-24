import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

const STEPS = [
  { title: () => m.studio_how_idea_title(), body: () => m.studio_how_idea_body() },
  { title: () => m.studio_how_reply_title(), body: () => m.studio_how_reply_body() },
  { title: () => m.studio_how_book_title(), body: () => m.studio_how_book_body() },
];

/** What asking for a quote leads to, in three steps: what a studio's page says before it has work to show. */
function HowItWorks(): ReactElement {
  return (
    <section className="flex flex-col gap-8">
      <h2 id="studio-how" className="font-serif text-3xl font-medium tracking-display">
        {m.studio_how_title()}
      </h2>
      <ol aria-labelledby="studio-how" className="grid gap-8 md:grid-cols-3">
        {STEPS.map(({ title, body }, index) => (
          // oxlint-disable-next-line react/no-array-index-key -- a step is its position
          <li key={index} className="flex flex-col gap-2 border-t border-border pt-4">
            {/* The list numbers the steps for a screen reader. */}
            <span aria-hidden="true" className="font-serif text-3xl font-medium tracking-display text-primary-text">
              {index + 1}
            </span>
            <h3 className="text-lg font-semibold">{title()}</h3>
            <p className="text-base text-muted-foreground">{body()}</p>
          </li>
        ))}
      </ol>
    </section>
  );
}

export { HowItWorks };
