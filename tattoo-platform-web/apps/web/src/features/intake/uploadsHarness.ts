import { act, renderHook } from "@testing-library/react";
import { vi } from "vite-plus/test";

import type { PutFile } from "@/lib/storePut.ts";
import type { Handler, Routes, SeenRequest } from "@/testing/stubApi.ts";
import { json, pause, stubApi } from "@/testing/stubApi.ts";

import { loadSendReference } from "./loadSendReference.ts";
import { useIntakeDraft } from "./useIntakeDraft.ts";
import { useIntakeSession } from "./useIntakeSession.ts";
import type { UseReferenceUploads } from "./useReferenceUploads.ts";
import { useReferenceUploads } from "./useReferenceUploads.ts";

// The upload's chunk, once: the tests time the requests, not the module.
await loadSendReference();

// The upload hook with its real draft and session, against a stubbed API and a stubbed PUT.

const PREVIEW = "blob:local/preview";
const SESSIONS = "POST /public/studios/demo/intake/sessions";
const UPLOADS = "POST /public/studios/demo/intake/uploads";
const MIB = 1_048_576;
const CREATED = 201;
const ACCEPTED = 202;
const SETTLE_MS = 20;
/** Numbers the forms opened: each is a visit of its own. */
let visits = 0;

function complete(mediaId: string): string {
  return `${UPLOADS}/${mediaId}/complete`;
}

function image(name = "rosa.jpg", type = "image/jpeg", bytes = 3): File {
  return new File([new Uint8Array(bytes)], name, { type });
}

/** Answers with the next of `ids` each time an upload is created. */
function uploads(...ids: string[]): Handler {
  const left = [...ids];
  return () =>
    Response.json(
      {
        mediaId: left.shift() ?? "none-left",
        uploadUrl: "https://blobs.test/put",
        uploadHeaders: { "Content-Type": "image/jpeg" },
        expiresAt: "2026-12-22T12:15:00Z",
      },
      { status: CREATED },
    );
}

const session = json(CREATED, { token: "tok", expiresAt: "2026-12-29T10:00:00Z" });
const processing = json(ACCEPTED, { state: "processing" });

/** An API where every upload m1, m2, m3 goes through. Afresh for each test: it counts the uploads. */
function working(): Routes {
  return {
    [SESSIONS]: session,
    [UPLOADS]: uploads("m1", "m2", "m3"),
    [complete("m1")]: processing,
    [complete("m2")]: processing,
    [complete("m3")]: processing,
  };
}

async function settle(): Promise<void> {
  await act(async () => {
    await pause(SETTLE_MS);
  });
}

interface OpenUploads {
  uploads: () => UseReferenceUploads;
  seen: SeenRequest[];
  /** Each time an upload found out that the intake had arrived: how many images did not go with it. */
  missed: number[];
  leave: () => void;
}

function open(routes: Routes, put: PutFile = vi.fn<PutFile>(() => Promise.resolve())): OpenUploads {
  const seen = stubApi(routes);
  const missed: number[] = [];
  const onArrived = (count: number): void => {
    missed.push(count);
  };
  visits += 1;
  const visit = `visit-${visits}`;
  const { result, unmount } = renderHook(() => {
    const draft = useIntakeDraft("demo", []);
    return useReferenceUploads("demo", useIntakeSession("demo", visit, draft), { draft, put, onArrived });
  });
  return { uploads: () => result.current, seen, missed, leave: unmount };
}

async function add(form: OpenUploads, ...files: File[]): Promise<void> {
  act(() => {
    form.uploads().add(files);
  });
  await settle();
}

/** Lets go of the image listed at `index`, as its button does. */
async function letGoOf(form: OpenUploads, index: number): Promise<void> {
  const id = form.uploads().items.map((item) => item.id)[index];
  act(() => {
    form.uploads().remove(String(id));
  });
  await settle();
}

/** Stubs the browser's local previews, and returns the ones let go of. */
function stubPreviews(): string[] {
  const revoked: string[] = [];
  vi.spyOn(URL, "createObjectURL").mockReturnValue(PREVIEW);
  vi.spyOn(URL, "revokeObjectURL").mockImplementation((url) => {
    revoked.push(url);
  });
  return revoked;
}

export type { OpenUploads };
export {
  add,
  complete,
  image,
  letGoOf,
  MIB,
  open,
  PREVIEW,
  SESSIONS,
  settle,
  SETTLE_MS,
  stubPreviews,
  uploads,
  UPLOADS,
  working,
};
