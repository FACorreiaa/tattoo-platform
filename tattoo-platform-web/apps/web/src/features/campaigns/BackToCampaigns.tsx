import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

/** Back to the campaign list, as a text link in `primary-text`, 44 px tall. */
function BackToCampaigns(): ReactElement {
  return (
    <Link
      to="/app/campaigns"
      className="inline-flex min-h-11 items-center self-start font-medium text-primary-text underline-offset-4 transition-colors duration-fast ease-out hover:underline"
    >
      {m.campaigns_back()}
    </Link>
  );
}

export { BackToCampaigns };
