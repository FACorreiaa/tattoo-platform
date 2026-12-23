import { cleanup, render, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { ChipGroup } from "./ChipGroup.tsx";

const OPTIONS = [
  { value: "yes", label: "Sim" },
  { value: "no", label: "Não" },
] as const;
const change = vi.fn<(value: string) => void>();

function Question({ error }: { error?: string | undefined }): ReactElement {
  return <ChipGroup label="Pergunta" value="" onChange={change} options={OPTIONS} error={error} />;
}

function borders(): boolean[] {
  return screen.getAllByRole("radio").map((chip) => chip.classList.contains("border-destructive"));
}

describe(ChipGroup, () => {
  afterEach(() => {
    cleanup();
  });

  it("marks every chip of an invalid group with the error's border, as a field has", () => {
    render(<Question />);

    expect(borders()).toStrictEqual([false, false]);

    cleanup();
    render(<Question error="Escolhe uma." />);

    expect(borders()).toStrictEqual([true, true]);
    expect(screen.getAllByRole("radio").some((chip) => chip.classList.contains("border-input"))).toBe(false);
  });
});
