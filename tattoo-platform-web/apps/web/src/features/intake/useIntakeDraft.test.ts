import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { EMPTY_DRAFT } from "./draftStorage.ts";
import { useIntakeDraft } from "./useIntakeDraft.ts";

const STYLES = [{ id: "fineline", name: "Fineline" }];
const KEY = "tp-intake:demo";
const DAY_MS = 86_400_000;
const START = new Date("2026-12-22T10:00:00Z");

function stored(): string {
  return localStorage.getItem(KEY) ?? "";
}

/** Writes a draft as an earlier visit did, then comes back `days` later. */
function comeBackAfter(days: number): ReturnType<typeof useIntakeDraft> {
  const before = renderHook(() => useIntakeDraft("demo", STYLES));
  act(() => {
    before.result.current.update({ id: "d1", idea: "Uma andorinha", token: "tok", references: ["m1"] });
  });
  before.unmount();
  vi.setSystemTime(START.getTime() + days * DAY_MS);
  return renderHook(() => useIntakeDraft("demo", STYLES)).result.current;
}

describe(useIntakeDraft, () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ["Date"], now: START });
  });

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.restoreAllMocks();
    localStorage.clear();
  });

  it("keeps the answers, the token and the media ids for the next visit", () => {
    expect(comeBackAfter(6.9).draft).toStrictEqual({
      ...EMPTY_DRAFT,
      id: "d1",
      idea: "Uma andorinha",
      token: "tok",
      references: ["m1"],
    });
  });

  it("discards a draft older than 7 days, and forgets it", () => {
    expect(comeBackAfter(7.1).draft).toStrictEqual(EMPTY_DRAFT);
    expect(stored()).toBe("");
  });

  it("counts the 7 days from the last change", () => {
    const { draft, update } = comeBackAfter(6);

    expect(draft.idea).toBe("Uma andorinha");

    act(() => {
      update({ name: "Ana" });
    });
    vi.setSystemTime(START.getTime() + 12 * DAY_MS);

    expect(renderHook(() => useIntakeDraft("demo", STYLES)).result.current.draft).toMatchObject({
      idea: "Uma andorinha",
      name: "Ana",
    });
  });

  it("keeps one draft per studio", () => {
    comeBackAfter(0);

    expect(renderHook(() => useIntakeDraft("outro", STYLES)).result.current.draft).toStrictEqual(EMPTY_DRAFT);
  });

  it("clears the draft, in the browser too", () => {
    const { result } = renderHook(() => useIntakeDraft("demo", STYLES));
    act(() => {
      result.current.update({ idea: "Uma andorinha" });
    });

    expect(stored()).toContain("andorinha");

    act(() => {
      result.current.clear();
    });

    expect(result.current.draft).toStrictEqual(EMPTY_DRAFT);
    expect(stored()).toBe("");
  });

  it("keeps two changes made before a render", () => {
    const { result } = renderHook(() => useIntakeDraft("demo", STYLES));
    act(() => {
      result.current.update({ idea: "Uma andorinha" });
      result.current.update({ name: "Ana" });
    });

    expect(result.current.draft).toMatchObject({ idea: "Uma andorinha", name: "Ana" });
    expect(result.current.current()).toBe(result.current.draft);
  });

  it.each([
    ["not JSON", "{"],
    ["another shape", JSON.stringify({ savedAt: START.getTime(), draft: 7 })],
    ["no date", JSON.stringify({ draft: { idea: "x" } })],
  ])("starts afresh from a stored draft that is %s", (_name, text) => {
    localStorage.setItem(KEY, text);

    expect(renderHook(() => useIntakeDraft("demo", STYLES)).result.current.draft).toStrictEqual(EMPTY_DRAFT);
  });

  it("leaves out stored answers the form does not offer", () => {
    const draft = {
      id: "d1",
      idea: "Uma andorinha",
      zone: "tail",
      source: 3,
      preferredDays: ["mon", "someday"],
      references: [1],
    };
    localStorage.setItem(KEY, JSON.stringify({ savedAt: START.getTime(), draft }));

    expect(renderHook(() => useIntakeDraft("demo", STYLES)).result.current.draft).toStrictEqual({
      ...EMPTY_DRAFT,
      id: "d1",
      idea: "Uma andorinha",
      preferredDays: ["mon"],
    });
  });

  it("keeps the style chosen and the one looked at while the studio offers them, and drops them after", () => {
    const draft = { id: "d1", idea: "Uma andorinha", styleId: "gone", stylePick: "fineline" };
    localStorage.setItem(KEY, JSON.stringify({ savedAt: START.getTime(), draft }));

    expect(renderHook(() => useIntakeDraft("demo", STYLES)).result.current.draft).toStrictEqual({
      ...EMPTY_DRAFT,
      id: "d1",
      idea: "Uma andorinha",
      stylePick: "fineline",
    });
  });

  it("still works, for this visit, in a browser that refuses storage", () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new DOMException("denied", "SecurityError");
    });
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new DOMException("denied", "SecurityError");
    });
    const { result } = renderHook(() => useIntakeDraft("demo", STYLES));
    act(() => {
      result.current.update({ idea: "Uma andorinha" });
    });

    expect(result.current.draft.idea).toBe("Uma andorinha");
  });
});
