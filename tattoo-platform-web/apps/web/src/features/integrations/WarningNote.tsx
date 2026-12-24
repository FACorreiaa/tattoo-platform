import { TriangleAlertIcon } from "lucide-react";
import type { ReactElement, ReactNode } from "react";

/** Something that does not work and that the artist can put right: the warning icon, and words. */
function WarningNote({ children }: { children: ReactNode }): ReactElement {
  return (
    <div className="flex items-start gap-2 text-base">
      <TriangleAlertIcon aria-hidden="true" strokeWidth={1.5} className="mt-0.5 size-5 shrink-0 text-warning" />
      <div className="flex min-w-0 flex-col gap-1 wrap-anywhere">{children}</div>
    </div>
  );
}

export { WarningNote };
