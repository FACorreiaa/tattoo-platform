import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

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
});
