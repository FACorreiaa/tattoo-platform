import type { sendReference, uploadFailure } from "./sendReference.ts";

/** What sends an image, and what to say when it did not go. */
interface UploadCode {
  sendReference: typeof sendReference;
  uploadFailure: typeof uploadFailure;
}

/**
 * The upload's chunk, asked for when the images' step opens and again for each image. Undefined when it does not
 * arrive: after a deploy the server no longer has the chunks of the page that is open. Nothing here remembers that.
 */
async function loadSendReference(): Promise<UploadCode | undefined> {
  try {
    return await import("./sendReference.ts");
  } catch {
    return undefined;
  }
}

export type { UploadCode };
export { loadSendReference };
