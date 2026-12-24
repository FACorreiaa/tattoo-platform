import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { formatNumber, plural } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";
import { Badge } from "@/ui/Badge.tsx";

import { newIntakesQuery } from "./intakeQueries.ts";

/**
 * How many requests are new, on "Pedidos" in the navigation: the number to the eye, in the ink since someone is
 * waiting for an answer, and "3 novos" to a screen reader. Nothing while there are none, and nothing when the count cannot be had.
 */
function NewIntakesBadge({
  studioSlug,
  corner = false,
}: {
  studioSlug: string;
  /** Over the icon of a tab, rather than at the end of a row. */
  corner?: boolean;
}): ReactElement | undefined {
  const { data } = useQuery(newIntakesQuery(studioSlug));
  const count = data?.counts.new ?? 0;
  if (count === 0) {
    return undefined;
  }
  const number = formatNumber(count);
  const words = plural(
    count,
    () => m.inbox_new_one(),
    () => m.inbox_new_other({ count: number }),
  );
  return (
    <>
      <span
        aria-hidden="true"
        className={corner ? "absolute top-0.5 left-1/2 inline-flex translate-x-2" : "ml-auto inline-flex pl-2"}
      >
        <Badge className={`bg-primary text-primary-foreground ${corner ? "rounded-full px-1.5 py-0" : ""}`}>
          {number}
        </Badge>
      </span>
      <span className="sr-only">{` ${words}`}</span>
    </>
  );
}

export { NewIntakesBadge };
