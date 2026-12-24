import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";

/** "Pedir orçamento", where there is nothing to book. */
function QuoteLink({ slug }: { slug: string }): ReactElement {
  const params = useMemo(() => ({ slug }), [slug]);
  return (
    <Link to="/$slug/intake" params={params} className={linkButtonStyles("primary")}>
      {m.intake_ask()}
    </Link>
  );
}

export { QuoteLink };
