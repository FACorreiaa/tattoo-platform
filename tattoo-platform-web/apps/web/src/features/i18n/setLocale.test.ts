import { afterEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { LOCALE_STORAGE_KEY, setLocale } from "./locale.ts";

describe(setLocale, () => {
  afterEach(() => {
    localStorage.clear();
  });

  it("switches the message language, persists the choice and sets <html lang>", () => {
    setLocale("es");

    expect(m.common_loading()).toBe("Cargando…");
    expect(localStorage.getItem(LOCALE_STORAGE_KEY)).toBe("es");
    expect(document.documentElement.lang).toBe("es");

    setLocale("pt-PT");

    expect(m.common_loading()).toBe("A carregar…");
    expect(document.documentElement.lang).toBe("pt-PT");
  });
});
