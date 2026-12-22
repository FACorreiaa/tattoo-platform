import type { sendReference } from "./sendReference.ts";

/** The upload's chunk: only a visitor who adds an image needs it. One that does not arrive is an image not sent. */
function loadSendReference(): Promise<{ sendReference: typeof sendReference }> {
  return import("./sendReference.ts");
}

export { loadSendReference };
