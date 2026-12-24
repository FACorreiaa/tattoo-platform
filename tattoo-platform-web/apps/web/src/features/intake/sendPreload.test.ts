import { cleanup, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { settle, visit } from "./intakeHarness.ts";
import { loadSendIntake } from "./loadSendIntake.ts";

vi.mock(import("./loadSendIntake.ts"), async (load) => {
  const actual = await load();
  return { ...actual, loadSendIntake: vi.fn<typeof loadSendIntake>(() => Promise.resolve(undefined)) };
});

describe("the code that sends the request, before it is needed", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("is asked for as the form opens, and says nothing when it does not arrive", async () => {
    expect.assertions(2);

    visit();
    await screen.findByRole("heading", { level: 1 });
    await settle();

    expect(loadSendIntake).toHaveBeenCalledWith();
    expect(screen.queryByRole("alert")).toBeNull();
  });
});
