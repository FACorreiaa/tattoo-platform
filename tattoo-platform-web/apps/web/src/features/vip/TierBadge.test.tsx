import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vite-plus/test";

import { TierBadge } from "./TierBadge.tsx";

/** The same studio-chosen name at each rank. */
const TIERS: Readonly<Record<number, { rank: number; name: string }>> = {
  1: { rank: 1, name: "Família" },
  2: { rank: 2, name: "Família" },
  3: { rank: 3, name: "Família" },
  4: { rank: 4, name: "Família" },
};

describe(TierBadge, () => {
  afterEach(cleanup);

  it.each([
    [1, "bg-tier-bronze"],
    [2, "bg-tier-silver"],
    [3, "bg-tier-gold"],
    [4, "bg-tier-black"],
  ])("colours rank %i with its token and prints the studio's own name", (rank, token) => {
    render(<TierBadge tier={TIERS[rank]} />);

    expect(screen.getByText("Família").classList.contains(token)).toBe(true);
  });

  it("renders nothing for a client with no tier", () => {
    // oxlint-disable-next-line unicorn/no-null -- the API's own "no tier"
    const { container } = render(<TierBadge tier={null} />);

    expect(container.childElementCount).toBe(0);
  });
});
