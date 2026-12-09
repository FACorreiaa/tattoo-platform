import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vite-plus/test";

import { TextField } from "./TextField.tsx";

describe(TextField, () => {
  afterEach(cleanup);

  it("labels its input", () => {
    render(<TextField label="Email" type="email" />);
    const input = screen.getByLabelText("Email");

    expect(input.tagName).toBe("INPUT");
    expect(input.hasAttribute("aria-invalid")).toBe(false);
  });

  it("exposes the error through aria-invalid and aria-describedby", () => {
    render(<TextField label="Email" error="Escreve um email válido." />);
    const input = screen.getByLabelText("Email");
    const describedBy = String(input.getAttribute("aria-describedby"));

    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(document.querySelector(`#${describedBy}`)).toHaveProperty("textContent", "Escreve um email válido.");
  });

  it("describes the input with its help text when there is no error", () => {
    render(<TextField label="Email" description="Enviamos-te um link." />);
    const input = screen.getByLabelText("Email");

    expect(input.getAttribute("aria-describedby")).toBe(screen.getByText("Enviamos-te um link.").id);
  });
});
