import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { Button } from "./Button.tsx";

describe(Button, () => {
  afterEach(cleanup);

  it("is a button named by its label", () => {
    render(<Button>Enviar link</Button>);

    expect(screen.getByRole("button", { name: "Enviar link" })).toBeDefined();
  });

  it("fires onPress on click", () => {
    const onPress = vi.fn<() => void>();
    render(<Button onPress={onPress}>Enviar link</Button>);
    fireEvent.click(screen.getByRole("button"));

    expect(onPress).toHaveBeenCalledTimes(1);
  });

  // Enter and Space on a native <button> are a click in every browser; happy-dom does not synthesise
  // that, so the keyboard path is covered by the e2e specs, and here by the element being a real button.
  it("is a native button, so Enter and Space press it", () => {
    render(<Button>Enviar link</Button>);

    expect(screen.getByRole("button").tagName).toBe("BUTTON");
  });

  // happy-dom does not compute CSS, so this checks the token class that gives min-height: 2.75rem (44 px).
  it.each(["primary", "secondary", "ghost", "quiet", "link"] as const)(
    "has the 44 px minimum height as %s",
    (variant) => {
      render(<Button variant={variant}>Enviar link</Button>);

      expect(screen.getByRole("button").classList.contains("min-h-11")).toBe(true);
    },
  );

  it("fills a secondary button and leaves a link button bare", () => {
    render(
      <>
        <Button variant="secondary">Adicionar</Button>
        <Button variant="link">Ver tudo</Button>
      </>,
    );
    const link = screen.getByRole("button", { name: "Ver tudo" });

    expect(screen.getByRole("button", { name: "Adicionar" }).classList.contains("bg-secondary")).toBe(true);
    expect(link.classList.contains("text-primary-text")).toBe(true);
    expect([...link.classList].some((name) => name.startsWith("bg-"))).toBe(false);
  });

  it("draws no border and no disabled fill on a quiet button", () => {
    render(
      <Button variant="quiet" isDisabled aria-label="Subir">
        ↑
      </Button>,
    );
    const { classList } = screen.getByRole("button", { name: "Subir" });

    expect(classList.contains("border-input")).toBe(false);
    expect(classList.contains("disabled:bg-transparent")).toBe(true);
    expect(classList.contains("disabled:bg-muted")).toBe(false);
  });

  it("is not pressable when disabled", () => {
    const onPress = vi.fn<() => void>();
    render(
      <Button isDisabled onPress={onPress}>
        Enviar link
      </Button>,
    );
    const button = screen.getByRole("button");
    fireEvent.click(button);

    expect(onPress).not.toHaveBeenCalled();
    expect(button.hasAttribute("disabled")).toBe(true);
  });

  it("is type button by default, submit when asked", () => {
    render(
      <>
        <Button>Cancelar</Button>
        <Button type="submit">Enviar link</Button>
      </>,
    );

    expect(screen.getByRole("button", { name: "Cancelar" }).getAttribute("type")).toBe("button");
    expect(screen.getByRole("button", { name: "Enviar link" }).getAttribute("type")).toBe("submit");
  });

  describe("pending", () => {
    it("sets aria-busy, keeps its name and does not fire onPress", () => {
      const onPress = vi.fn<() => void>();
      render(
        <Button isPending onPress={onPress}>
          Enviar link
        </Button>,
      );
      const button = screen.getByRole("button", { name: "Enviar link" });
      fireEvent.click(button);

      expect(button.getAttribute("aria-busy")).toBe("true");
      expect(button.getAttribute("aria-disabled")).toBe("true");
      expect(onPress).not.toHaveBeenCalled();
    });

    it("cannot submit its form a second time", () => {
      render(
        <Button isPending type="submit">
          Enviar link
        </Button>,
      );

      expect(screen.getByRole("button").getAttribute("type")).toBe("button");
    });

    it("stays focusable", () => {
      render(<Button isPending>Enviar link</Button>);
      const button = screen.getByRole("button");
      button.focus();

      expect(document.activeElement).toBe(button);
      expect(button.hasAttribute("disabled")).toBe(false);
    });

    it("keeps the label in place, invisible, so the width does not change", () => {
      render(<Button isPending>Enviar link</Button>);

      expect(screen.getByText("Enviar link").classList.contains("opacity-0")).toBe(true);
    });

    // happy-dom does not evaluate media queries, so these check the motion-reduce classes that swap them.
    it("shows a spinner, replaced by a static label under reduced motion", () => {
      render(<Button isPending>Enviar link</Button>);
      const button = screen.getByRole("button");
      const spinner = button.querySelector("[data-slot=spinner]");
      const still = button.querySelector("[data-slot=pending-label]");

      expect(spinner?.classList.contains("animate-spin")).toBe(true);
      expect(spinner?.classList.contains("motion-reduce:hidden")).toBe(true);
      expect(still?.textContent).toBe(m.common_loading());
      expect(still?.classList.contains("hidden")).toBe(true);
      expect(still?.classList.contains("motion-reduce:inline")).toBe(true);
    });

    it("shows neither the spinner nor the static label at rest", () => {
      render(<Button>Enviar link</Button>);
      const button = screen.getByRole("button");

      expect(button.querySelector("[data-slot=spinner]")).toBeNull();
      expect(button.querySelector("[data-slot=pending-label]")).toBeNull();
      expect(button.hasAttribute("aria-busy")).toBe(false);
    });
  });
});
