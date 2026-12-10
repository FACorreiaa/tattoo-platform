import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { LOCALE_STORAGE_KEY } from "./locale.ts";
import { LocaleBoundary } from "./LocaleBoundary.tsx";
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
    const names = screen.getAllByRole("option").map((option) => option.textContent);

    expect(names).toStrictEqual(["Português", "English", "Español"]);
  });

  it("has an accessible name from messages and a 44 px target", () => {
    render(<LocaleSwitcher />);
    const select = screen.getByRole("combobox", { name: m.locale_switcher_label() });

    expect(select.classList.contains("min-h-11")).toBe(true);
    expect(select.classList.contains("appearance-none")).toBe(true);
  });

  it("persists English as tp.locale and sets the document language", () => {
    render(<LocaleSwitcher />);
    fireEvent.change(screen.getByRole("combobox"), { target: { value: "en" } });

    expect(localStorage.getItem("tp.locale")).toBe("en");
    expect(document.documentElement.lang).toBe("en");
  });

  it("takes focus back after the tree remounts for the new locale", () => {
    render(
      <LocaleBoundary>
        <LocaleSwitcher />
      </LocaleBoundary>,
    );
    const before = screen.getByRole("combobox");
    before.focus();
    fireEvent.change(before, { target: { value: "es" } });
    const after = screen.getByRole("combobox");

    expect(after).not.toBe(before);
    expect(document.activeElement).toBe(after);
    expect(after.id).toBe("locale-switcher");
  });

  it("does not take focus on its next mount when the chosen locale was already active", () => {
    const { unmount } = render(<LocaleSwitcher />);
    fireEvent.change(screen.getByRole("combobox"), { target: { value: "pt-PT" } });
    unmount();
    render(<LocaleSwitcher />);

    expect(document.activeElement).not.toBe(screen.getByRole("combobox"));
  });
});
