import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vite-plus/test";

import { StatusBadge } from "./StatusBadge.tsx";

describe(StatusBadge, () => {
  afterEach(cleanup);

  it.each([
    ["good", "text-success"],
    ["waiting", "text-warning"],
  ] as const)("shows a %s status with its colour and an icon", (state, colour) => {
    const { container } = render(<StatusBadge state={state}>Confirmada</StatusBadge>);

    expect(screen.getByText("Confirmada").classList.contains(colour)).toBe(true);
    expect(container.querySelectorAll("svg")).toHaveLength(1);
  });

  it("shows any other status as a plain badge", () => {
    const { container } = render(<StatusBadge state="plain">Arquivado</StatusBadge>);

    expect(screen.getByText("Arquivado").classList.contains("text-muted-foreground")).toBe(true);
    expect(container.querySelector("svg")).toBeNull();
  });
});
