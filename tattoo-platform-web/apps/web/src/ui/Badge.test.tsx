import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vite-plus/test";

import { Badge } from "./Badge.tsx";

describe(Badge, () => {
  afterEach(cleanup);

  it.each([
    ["bronze", "Bronze"],
    ["silver", "Silver"],
    ["gold", "Gold"],
    ["black", "Black"],
  ] as const)("prints the %s tier's name", (tier, name) => {
    const { container } = render(<Badge tier={tier} />);

    expect(container.textContent).toBe(name);
  });

  it("prints a tier's own label, in the tier's colours, when it has one", () => {
    render(<Badge tier="silver" label="Prata" />);

    expect(screen.getByText("Prata").classList.contains("bg-tier-silver")).toBe(true);
  });

  it("prints its children when it has no tier", () => {
    const { container } = render(<Badge>Demo</Badge>);

    expect(container.textContent).toBe("Demo");
    expect(screen.getByText("Demo").classList.contains("bg-surface-overlay")).toBe(true);
  });

  it("types a tier badge without children and a plain badge with them", () => {
    // @ts-expect-error -- a tier badge always prints the tier name, so it takes no children
    const tierWithChildren = <Badge tier="gold">3</Badge>;
    // @ts-expect-error -- a plain badge must say something
    const plainWithoutChildren = <Badge />;

    expect(tierWithChildren).toBeDefined();
    expect(plainWithoutChildren).toBeDefined();
  });
});
