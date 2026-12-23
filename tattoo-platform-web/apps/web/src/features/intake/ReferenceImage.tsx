import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import type { ReferenceItem } from "./references.ts";

/**
 * A reference image, from the visitor's own file. One sent in an earlier visit has no file here any more
 * and nothing public to fetch, so its name stands in for it.
 */
function ReferenceImage({ item, number }: { item: ReferenceItem; number: number }): ReactElement {
  const name = m.intake_refs_name({ number: String(number) });
  if (item.preview === undefined) {
    return (
      <div className="flex aspect-square w-full items-center justify-center rounded-md border border-border bg-muted p-2 text-center text-sm text-muted-foreground">
        {name}
      </div>
    );
  }
  return (
    <img
      src={item.preview}
      alt={name}
      className="aspect-square w-full rounded-md border border-border bg-muted object-cover"
    />
  );
}

export { ReferenceImage };
