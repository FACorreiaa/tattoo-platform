import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { LinkFields } from "./LinkFields.tsx";
import { MAX_LINKS } from "./profileQueries.ts";
import type { LinkRows } from "./useLinkRows.ts";
import type { ProfileErrors } from "./useProfileSave.ts";

/** Up to 5 links, in the order they appear on the page, each with its own error when the API refuses it. */
function ProfileLinks({ links, errors }: { links: LinkRows; errors: ProfileErrors }): ReactElement {
  const { rows, change, remove, add } = links;
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="pb-2 text-xl font-semibold">{m.profile_links_title()}</legend>
      {rows.length > 0 && (
        <ol className="flex flex-col divide-y divide-border">
          {rows.map((row, index) => (
            <LinkFields
              key={row.key}
              row={row}
              index={index}
              error={errors.link?.index === index ? errors.link.message : undefined}
              onChange={change}
              onRemove={remove}
            />
          ))}
        </ol>
      )}
      {errors.links !== undefined && <ErrorNote>{errors.links}</ErrorNote>}
      <div className="flex flex-col items-start gap-2 pt-2">
        <Button isDisabled={rows.length >= MAX_LINKS} onPress={add}>
          {m.profile_link_add()}
        </Button>
        {rows.length >= MAX_LINKS && <p className="text-sm text-muted-foreground">{m.profile_links_hint()}</p>}
      </div>
    </fieldset>
  );
}

export { ProfileLinks };
