import type { ReactElement, ReactNode } from "react";

/** One line of `Facts`: what it is, and the fact. Nothing without one. */
function Fact({ name, children }: { name: string; children: string | undefined }): ReactElement | undefined {
  if (children === undefined) {
    return undefined;
  }
  return (
    <div className="flex flex-col">
      <dt className="text-sm text-muted-foreground">{name}</dt>
      <dd className="text-base wrap-anywhere tabular-nums">{children}</dd>
    </div>
  );
}

/** A session in a few lines. */
function Facts({ children }: { children: ReactNode }): ReactElement {
  return <dl className="flex flex-col gap-3">{children}</dl>;
}

export { Fact, Facts };
