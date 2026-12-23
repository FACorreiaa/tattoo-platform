import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import type { Routes } from "@/testing/stubApi.ts";

import {
  INTAKE,
  keepDraft,
  KNOWN,
  on,
  press,
  rules,
  settle,
  speak,
  STUDIO_NAME,
  visit,
  VISITOR,
} from "./intakeHarness.ts";
import { loadPrivacyDialog } from "./loadPrivacyDialog.ts";

vi.mock(import("./loadPrivacyDialog.ts"), { spy: true });

const TEXT = "Só para te <b>responder</b>.\nDepois apagamos.";

/** Opens the contact step of a studio with this privacy text, or with none. */
async function openContact(privacyText?: string, routes: Routes = {}, title = m.intake_step_contact()): Promise<void> {
  keepDraft();
  visit({ [INTAKE]: rules(privacyText === undefined ? {} : { privacyText }), ...routes }, "#contact");
  await on(title);
}

function button(): HTMLElement | null {
  return screen.queryByRole("button", { name: m.intake_privacy() });
}

describe("the studio's privacy text", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    vi.clearAllMocks();
    localStorage.clear();
  });

  it("opens from a button beside the contact line, as it was typed and never as HTML", async () => {
    expect.assertions(4);

    await openContact(TEXT);

    expect(screen.queryByRole("dialog")).toBeNull();

    press(m.intake_privacy());
    const dialog = await screen.findByRole("dialog", { name: m.intake_privacy() });

    expect(dialog.textContent).toContain(TEXT);
    expect(dialog.querySelector("b")).toBeNull();
    expect(screen.getByText(/<b>responder<\/b>/u).className).toContain("whitespace-pre-line");
  });

  it("gives focus back to the button when it is closed, and opens again", async () => {
    expect.assertions(3);

    await openContact(TEXT);
    press(m.intake_privacy());
    await screen.findByRole("dialog");
    press(m.common_close());
    await settle();

    expect(screen.queryByRole("dialog")).toBeNull();
    expect(document.activeElement).toBe(button());

    press(m.intake_privacy());

    await expect(screen.findByRole("dialog")).resolves.toBeDefined();
  });

  it("has no button at a studio that wrote none", async () => {
    expect.assertions(2);

    await openContact();

    expect(screen.getByText(m.intake_contact_notice({ studio: STUDIO_NAME }))).toBeDefined();
    expect(button()).toBeNull();
  });

  it("is there for a client on their personal link, who gives no contact", async () => {
    expect.assertions(2);

    await openContact(TEXT, { [VISITOR]: KNOWN }, m.intake_known_hello({ name: "Ana" }));

    expect(screen.queryByLabelText(m.intake_name_label())).toBeNull();
    expect(button()).not.toBeNull();
  });

  it("stays in the studio's own words when the page changes language", async () => {
    expect.assertions(1);

    await openContact(TEXT);
    await speak("en");
    await on(m.intake_step_contact());
    press("Privacy");
    const dialog = await screen.findByRole("dialog", { name: "Privacy" });

    expect(dialog.textContent).toContain(TEXT);
  });

  it("shows on the page itself, with focus, when the dialog's code does not arrive", async () => {
    expect.assertions(3);

    vi.mocked(loadPrivacyDialog).mockRejectedValueOnce(new TypeError("Failed to fetch"));
    await openContact(TEXT);
    press(m.intake_privacy());
    await settle();

    expect(screen.queryByRole("dialog")).toBeNull();
    expect(document.activeElement?.textContent).toBe(TEXT);
    expect(button()).toBeNull();
  });
});
