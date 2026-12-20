import { apiClient } from "@/lib/api.ts";
import { ApiFailureError } from "@/lib/apiFailure.ts";

/** A minted personal link, and whether it reached the clipboard. */
interface CopiedLink {
  url: string;
  copied: boolean;
}

/** A new personal link for the client. Every call mints one; the earlier ones keep working until revoked. */
async function mintClientLink(clientId: string): Promise<string> {
  const { data, error, response } = await apiClient.POST("/clients/{clientId}/link", {
    params: { path: { clientId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /clients/{clientId}/link", response, error);
  }
  return data.url;
}

/** Every personal link of the client stops working. */
async function revokeClientLinks(clientId: string): Promise<void> {
  const { error, response } = await apiClient.POST("/clients/{clientId}/link/revoke", {
    params: { path: { clientId } },
  });
  if (!response.ok) {
    throw new ApiFailureError("POST /clients/{clientId}/link/revoke", response, error);
  }
}

async function blobOf(text: Promise<string>): Promise<Blob> {
  return new Blob([await text], { type: "text/plain" });
}

/** Waits for a promise whose failure is someone else's to report. */
async function settled(promise: Promise<unknown>): Promise<void> {
  try {
    await promise;
  } catch {
    // Reported by the promise it was derived from.
  }
}

/**
 * Hands the clipboard a promise of the text. The write starts now, inside the press, and takes the text
 * when it arrives: the one way to copy something fetched on the press on an iPhone. False where the
 * browser has no such clipboard items, refuses, or the text never comes.
 */
async function writeWhenReady(text: Promise<string>): Promise<boolean> {
  const blob = blobOf(text);
  // A failed mint is reported by `text` itself, to the caller; this copy of it has nobody to tell.
  void settled(blob);
  try {
    await navigator.clipboard.write([new ClipboardItem({ "text/plain": blob })]);
    return true;
  } catch {
    return false;
  }
}

async function writeNow(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return false;
  }
}

/**
 * Mints a personal link and copies it. **Call it inside the press handler itself**, not from a mutation
 * function or after an `await`: the clipboard write has to start within the user's gesture (the mint is
 * awaited inside the clipboard item). Where that fails it tries a plain write once the link is known,
 * and `copied` says whether either worked, so the caller can show the link to copy by hand. Rejects
 * only when the link could not be minted.
 */
async function copyPersonalLink(clientId: string): Promise<CopiedLink> {
  const minted = mintClientLink(clientId);
  const early = await writeWhenReady(minted);
  const url = await minted;
  return { url, copied: early || (await writeNow(url)) };
}

export type { CopiedLink };
export { copyPersonalLink, mintClientLink, revokeClientLinks };
