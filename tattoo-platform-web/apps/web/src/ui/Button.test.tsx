import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { Button } from "./Button.tsx";

/** Enter goes down and comes up, as on a real keyboard; React Aria presses on key up. */
function pressEnter(element: HTMLElement): void {
  fireEvent.keyDown(element, { key: "Enter" });
  fireEvent.keyUp(element, { key: "Enter" });
}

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

  it("fires onPress on Enter", () => {
    const onPress = vi.fn<() => void>();
    render(<Button onPress={onPress}>Enviar link</Button>);
    const button = screen.getByRole("button");
    button.focus();
    pressEnter(button);

    expect(onPress).toHaveBeenCalledTimes(1);
  });

  // happy-dom does not compute CSS, so this checks the token class that gives min-height: 2.75rem (44 px).
  it.each(["primary", "ghost"] as const)("has the 44 px minimum height as %s", (variant) => {
    render(<Button variant={variant}>Enviar link</Button>);

    expect(screen.getByRole("button").classList.contains("min-h-11")).toBe(true);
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
    pressEnter(button);

    expect(onPress).not.toHaveBeenCalled();
    expect(button.hasAttribute("disabled")).toBe(true);
  });

  it("keeps React Aria's type: button by default, submit when asked", () => {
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
      button.focus();
      pressEnter(button);

      expect(button.getAttribute("aria-busy")).toBe("true");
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
