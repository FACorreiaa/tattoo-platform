import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

/** Back to the poll list, as a text link in `primary-text`, 44 px tall. */
function BackToPolls(): ReactElement {
  return (
    <Link
      to="/app/polls"
      className="inline-flex min-h-11 items-center self-start font-medium text-primary-text underline-offset-4 transition-colors duration-fast ease-out hover:underline"
    >
      {m.poll_back()}
    </Link>
  );
}

export { BackToPolls };
