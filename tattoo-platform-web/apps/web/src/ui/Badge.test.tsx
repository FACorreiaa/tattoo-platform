import { cleanup, render, screen } from "@testing-library/react";
import { CheckIcon } from "lucide-react";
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
    expect(screen.getByText("Demo").classList.contains("bg-muted")).toBe(true);
  });

  it.each([
    ["success", "text-success"],
    ["warning", "text-warning"],
  ] as const)("shows a %s status in words and with an icon", (tone, colour) => {
    const { container } = render(
      <Badge tone={tone} icon={CheckIcon}>
        Publicado
      </Badge>,
    );

    expect(container.textContent).toBe("Publicado");
    expect(screen.getByText("Publicado").classList.contains(colour)).toBe(true);
    expect(container.querySelector("svg")?.getAttribute("aria-hidden")).toBe("true");
  });

  it("types a tier badge without children and a plain badge with them", () => {
    // @ts-expect-error -- a tier badge always prints the tier name, so it takes no children
    const tierWithChildren = <Badge tier="gold">3</Badge>;
    // @ts-expect-error -- a plain badge must say something
    const plainWithoutChildren = <Badge />;
    // @ts-expect-error -- colour is never the only signal, so a tone needs its icon
    const toneWithoutIcon = <Badge tone="success">Publicado</Badge>;

    expect(tierWithChildren).toBeDefined();
    expect(plainWithoutChildren).toBeDefined();
    expect(toneWithoutIcon).toBeDefined();
  });
});
