import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";

/**
 * The Button's looks (DESIGN.md section 8) as plain classes: `buttonStyles` would bring the button and its variants
 * into this page's first load. Both have a border, so that a change of look moves nothing.
 */
const LOOKS = {
  primary: "border-transparent bg-primary text-primary-foreground hover:bg-primary-hover active:bg-primary-pressed",
  ghost: "border-input bg-transparent text-foreground hover:bg-accent active:bg-popover",
} as const;

/** "Pedir orçamento": the way to the studio's intake form. One screen has one `primary` (DESIGN.md section 12). */
function AskLink({
  slug,
  look,
  className,
}: {
  slug: string;
  look: keyof typeof LOOKS;
  /** Its size and place. */
  className: string;
}): ReactElement {
  const params = useMemo(() => ({ slug }), [slug]);
  return (
    <Link
      to="/$slug/intake"
      params={params}
      className={`items-center justify-center rounded-md border py-1 text-center text-base font-medium transition duration-fast ease-out motion-safe:active:scale-98 ${LOOKS[look]} ${className}`}
    >
      {m.intake_ask()}
    </Link>
  );
}

export { AskLink };
