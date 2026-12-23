import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";

import { readDraft } from "./draftStorage.ts";
import { on, press, SESSIONS, settle, type } from "./intakeHarness.ts";
import { loadSendReference } from "./loadSendReference.ts";
import { open } from "./styleHarness.ts";
import { image, stubPreviews } from "./uploadsHarness.ts";

vi.mock(import("./loadSendReference.ts"), () => ({
  // The chunk of a release that is gone.
  loadSendReference: vi.fn<typeof loadSendReference>(() => Promise.resolve(undefined)),
}));

const IDEA = "Uma andorinha.";

describe("the upload's code on the page", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
    stubPreviews();
    vi.mocked(loadSendReference).mockClear();
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    localStorage.clear();
  });

  it("is asked for on the idea step, before any image, and says nothing when it does not arrive", async () => {
    expect.assertions(3);

    await open();

    expect(loadSendReference).not.toHaveBeenCalled();

    press(m.intake_style_unsure());
    await on(m.intake_step_idea());
    await settle();

    expect(loadSendReference).toHaveBeenCalledWith();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("asks for a reload when an image needs it and it is not there, with the answers kept", async () => {
    expect.assertions(3);

    const seen = await open();
    press(m.intake_style_unsure());
    await on(m.intake_step_idea());
    type(m.intake_idea_label(), IDEA);
    fireEvent.change(screen.getByLabelText(m.intake_refs_add()), { target: { files: [image()] } });
    await settle();

    expect(screen.getByRole("alert").textContent).toBe(m.intake_refs_error_reload());
    expect(readDraft("demo")).toMatchObject({ idea: IDEA, unsent: 1 });
    // No session is begun at the studio for an image that cannot go.
    expect(seen.filter(({ key }) => key === SESSIONS)).toHaveLength(0);
  });
});
