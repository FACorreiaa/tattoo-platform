import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

/** Back to the posts, as a text link in `primary-text`, 44 px tall. */
function BackToPortfolio(): ReactElement {
  return (
    <Link
      to="/app/portfolio"
      className="inline-flex min-h-11 items-center self-start font-medium text-primary-text underline-offset-4 transition-colors duration-fast ease-out hover:underline"
    >
      {m.portfolio_back()}
    </Link>
  );
}

export { BackToPortfolio };
