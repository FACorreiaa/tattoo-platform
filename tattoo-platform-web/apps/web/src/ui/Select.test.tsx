import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { Select } from "./Select.tsx";

const OPTIONS = [
  { value: "", label: "Não indicado" },
  { value: "en", label: "English" },
];

describe(Select, () => {
  afterEach(cleanup);

  it("labels a native select and reports the chosen value", () => {
    const change = vi.fn<(value: string) => void>();
    render(<Select label="Idioma" value="" onChange={change} options={OPTIONS} />);
    const select = screen.getByLabelText("Idioma");
    fireEvent.change(select, { target: { value: "en" } });

    expect(select.tagName).toBe("SELECT");
    expect(change).toHaveBeenCalledWith("en");
  });

  it("exposes the error through aria-invalid and aria-describedby", () => {
    render(
      <Select label="Idioma" value="" onChange={vi.fn<(value: string) => void>()} options={OPTIONS} error="Escolhe." />,
    );
    const select = screen.getByLabelText("Idioma");
    const describedBy = String(select.getAttribute("aria-describedby"));

    expect(select.getAttribute("aria-invalid")).toBe("true");
    expect(document.querySelector(`#${CSS.escape(describedBy)}`)).toHaveProperty("textContent", "Escolhe.");
  });
});
