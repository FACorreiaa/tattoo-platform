import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { codeOf } from "@/lib/apiFailure.ts";
import type { Handler, SeenRequest } from "@/testing/stubApi.ts";
import { json, onceThen, stubApi } from "@/testing/stubApi.ts";

import { EMPTY_DRAFT, readDraft, writeDraft } from "./draftStorage.ts";
import { useIntakeDraft } from "./useIntakeDraft.ts";
import type { IntakeSession } from "./useIntakeSession.ts";
import { useIntakeSession } from "./useIntakeSession.ts";

const SESSIONS = "POST /public/studios/demo/intake/sessions";

/** Answers each start with the next of `tokens`. */
function tokens(...names: string[]): Handler {
  const left = [...names];
  return () =>
    Response.json({ token: left.shift() ?? "none-left", expiresAt: "2026-12-29T10:00:00Z" }, { status: 201 });
}

function open(handler: Handler): { session: () => IntakeSession; seen: SeenRequest[] } {
  const seen = stubApi({ [SESSIONS]: handler });
  const { result } = renderHook(() => {
    const draft = useIntakeDraft("demo", []);
    return useIntakeSession("demo", "visit", draft);
  });
  return { session: () => result.current, seen };
}

/** The way to ask for a session on the form of `visit` at the studio `slug`. */
function asking(slug: string, visit: string): () => Promise<string> {
  const { result } = renderHook(() => useIntakeSession(slug, visit, useIntakeDraft(slug, [])));
  return () => result.current.ensure();
}

describe(useIntakeSession, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("starts nothing until a session is needed, then keeps its token in the draft", async () => {
    expect.assertions(5);

    const { session, seen } = open(tokens("one"));

    expect(seen).toHaveLength(0);
    expect(session().token).toBeUndefined();

    await act(async () => {
      await expect(session().ensure()).resolves.toBe("one");
    });

    expect(session().token).toBe("one");
    expect(readDraft("demo").token).toBe("one");
  });

  it("starts one session for uploads that ask at the same time, and reuses it afterwards", async () => {
    expect.assertions(3);

    const { session, seen } = open(tokens("one", "two"));
    await act(async () => {
      await expect(Promise.all([session().ensure(), session().ensure(), session().ensure()])).resolves.toStrictEqual([
        "one",
        "one",
        "one",
      ]);
    });
    await act(async () => {
      await expect(session().ensure()).resolves.toBe("one");
    });

    expect(seen).toHaveLength(1);
  });

  it("starts a new one after the API refused the token, once however many requests it refused", async () => {
    expect.assertions(5);

    const { session, seen } = open(tokens("one", "two"));
    await act(async () => {
      await session().ensure();
    });
    act(() => {
      expect(session().renew("one")).toBe(true);
      expect(session().renew("one")).toBe(false);
    });

    expect(session().token).toBeUndefined();

    await act(async () => {
      await expect(session().ensure()).resolves.toBe("two");
    });

    expect(seen).toHaveLength(2);
  });

  it("keeps when the session ends, and nothing about the one before it", async () => {
    expect.assertions(2);

    const old = { token: "old", expiresAt: "2026-12-20T10:00:00Z", unanswered: true };
    writeDraft("demo", { ...EMPTY_DRAFT, ...old });
    const { session } = open(tokens("one"));
    act(() => {
      session().renew("old");
    });

    expect(readDraft("demo")).toStrictEqual(EMPTY_DRAFT);

    await act(async () => {
      await session().ensure();
    });

    expect(readDraft("demo")).toStrictEqual({ ...EMPTY_DRAFT, token: "one", expiresAt: "2026-12-29T10:00:00Z" });
  });

  it("passes a refusal on, and can start again after it", async () => {
    expect.assertions(2);

    const { session } = open(onceThen(json(429, { code: "too_many_sessions", message: "x" }), tokens("one")));
    await act(async () => {
      const failure: unknown = await session()
        .ensure()
        .catch((error: unknown) => error);

      expect(codeOf(failure)).toBe("too_many_sessions");

      await expect(session().ensure()).resolves.toBe("one");
    });
  });

  it("keeps the starts of two visits, and of two studios, apart", async () => {
    expect.assertions(1);

    stubApi({
      [SESSIONS]: tokens("one", "two"),
      "POST /public/studios/outro/intake/sessions": tokens("other"),
    });
    const asked = [asking("demo", "first"), asking("demo", "second"), asking("outro", "third")];
    await act(async () => {
      await expect(Promise.all(asked.map((ensure) => ensure()))).resolves.toStrictEqual(["one", "two", "other"]);
    });
  });
});
