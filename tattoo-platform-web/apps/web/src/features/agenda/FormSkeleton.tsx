import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

/** A form or a session's page on its way. */
function FormSkeleton(): ReactElement {
  return (
    <div aria-busy="true" className="flex max-w-(--container-prose) flex-col gap-6">
      <output className="sr-only">{m.common_loading()}</output>
      <span aria-hidden="true" className="h-11 w-full rounded-sm bg-muted motion-safe:animate-pulse" />
      <span aria-hidden="true" className="h-11 w-full rounded-sm bg-muted motion-safe:animate-pulse" />
      <span aria-hidden="true" className="h-11 w-40 rounded-sm bg-muted motion-safe:animate-pulse" />
    </div>
  );
}

export { FormSkeleton };
