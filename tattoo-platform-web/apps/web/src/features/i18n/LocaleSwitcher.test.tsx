import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { LOCALE_STORAGE_KEY } from "./locale.ts";
import { LocaleSwitcher } from "./LocaleSwitcher.tsx";

describe(LocaleSwitcher, () => {
  // happy-dom reports an English browser, so start from a stored Português: choosing English is then a change.
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    localStorage.clear();
  });

  it("offers the three endonyms", () => {
    render(<LocaleSwitcher />);
    fireEvent.click(screen.getByRole("button"));
    const names = screen.getAllByRole("option").map((option) => option.textContent);

    expect(names).toStrictEqual(["Português", "English", "Español"]);
  });

  it("has an accessible name and a 44 px trigger", () => {
    render(<LocaleSwitcher />);
    const trigger = screen.getByRole("button", { name: new RegExp(m.locale_switcher_label(), "u") });

    expect(trigger.hasAttribute("aria-labelledby")).toBe(true);
    expect(trigger.classList.contains("min-h-11")).toBe(true);
  });

  it("persists English as tp.locale and sets the document language", () => {
    render(<LocaleSwitcher />);
    fireEvent.click(screen.getByRole("button"));
    fireEvent.click(screen.getByRole("option", { name: "English" }));

    expect(localStorage.getItem("tp.locale")).toBe("en");
    expect(document.documentElement.lang).toBe("en");
  });
});
