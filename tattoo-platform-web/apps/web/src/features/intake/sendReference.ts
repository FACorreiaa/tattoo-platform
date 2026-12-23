import type { components } from "@tp/api-client";

import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, codeOf } from "@/lib/apiFailure.ts";
import type { PutFile } from "@/lib/storePut.ts";
import { putWithProgress } from "@/lib/storePut.ts";
import { m } from "@/paraglide/messages.js";

import { withToken } from "./intakeApi.ts";

type MediaUpload = components["schemas"]["MediaUpload"];

/** `POST /public/studios/{slug}/intake/uploads` for a reference image. A refusal throws. */
async function createReference(slug: string, token: string, file: File): Promise<MediaUpload> {
  const { data, error, response } = await apiClient.POST("/public/studios/{slug}/intake/uploads", {
    params: { path: { slug }, header: withToken(token) },
    body: { kind: "reference", contentType: file.type, bytes: file.size },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /intake/uploads", response, error);
  }
  return data;
}

/** Says the file has been sent. A lead takes it from then on: nobody waits for its variants here. */
async function completeReference(slug: string, token: string, mediaId: string): Promise<void> {
  const { data, error, response } = await apiClient.POST("/public/studios/{slug}/intake/uploads/{mediaId}/complete", {
    params: { path: { slug, mediaId }, header: withToken(token) },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /intake/uploads/{mediaId}/complete", response, error);
  }
}

interface SendReference {
  slug: string;
  token: string;
  file: File;
  signal: AbortSignal;
  onProgress: (progress: number) => void;
  /** How the file reaches the blob store; tests pass their own. */
  put?: PutFile | undefined;
}

/** The upload, the `PUT` of the file, and saying it is done: the media id the lead refers to it by. */
async function sendReference(request: SendReference): Promise<string> {
  const { slug, token, file, signal, onProgress, put = putWithProgress } = request;
  const { mediaId, uploadUrl: url, uploadHeaders: headers } = await createReference(slug, token, file);
  signal.throwIfAborted();
  await put({ url, headers, file, signal, onProgress });
  signal.throwIfAborted();
  await completeReference(slug, token, mediaId);
  return mediaId;
}

const UPLOAD_REFUSALS: Readonly<Record<string, () => string>> = {
  invalid_media_type: () => m.media_error_type(),
  invalid_media_size: () => m.intake_refs_error_size(),
  upload_incomplete: () => m.media_error_upload(),
  too_many_sessions: () => m.intake_error_too_many(),
};

/** Why one image was not sent, in words. The API's own message is never shown. */
function uploadFailure(error: unknown): string {
  const say = UPLOAD_REFUSALS[codeOf(error) ?? ""];
  return say === undefined ? m.intake_refs_error_send() : say();
}

export { sendReference, uploadFailure };
