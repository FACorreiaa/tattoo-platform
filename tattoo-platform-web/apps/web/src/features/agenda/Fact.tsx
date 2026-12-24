import type { ReactElement, ReactNode } from "react";

/** One fact about a session, under its label; nothing without children. */
function Fact({ label, children }: { label: string; children: ReactNode }): ReactElement | undefined {
  return children === undefined ? undefined : (
    <div className="flex flex-col gap-1 py-3 sm:grid sm:grid-cols-3 sm:gap-6">
      <dt className="text-sm font-medium text-muted-foreground">{label}</dt>
      <dd className="text-base wrap-anywhere whitespace-pre-line text-foreground sm:col-span-2">{children}</dd>
    </div>
  );
}

export { Fact };
