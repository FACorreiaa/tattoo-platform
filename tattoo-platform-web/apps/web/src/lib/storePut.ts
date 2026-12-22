const PERCENT = 100;
const OK_FIRST = 200;
const OK_LAST = 299;

/** Sends a file to the presigned URL with only the headers the API asked for, reporting the percent sent. */
type PutFile = (put: {
  url: string;
  headers: Readonly<Record<string, string>>;
  file: File;
  onProgress: (percent: number) => void;
  signal: AbortSignal;
}) => Promise<void>;

/**
 * The PUT, through `XMLHttpRequest`: `fetch` cannot report how much of a request body has been sent.
 * Only `headers` go with it, and no cookies: in production the URL is the blob store's, not ours.
 */
const putWithProgress: PutFile = async ({ url, headers, file, onProgress, signal }) => {
  // oxlint-disable-next-line promise/avoid-new -- XMLHttpRequest has events, not promises
  await new Promise<void>((resolve, reject) => {
    const request = new XMLHttpRequest();
    request.open("PUT", url);
    for (const [name, value] of Object.entries(headers)) {
      request.setRequestHeader(name, value);
    }
    request.upload.addEventListener("progress", (event) => {
      if (event.lengthComputable && event.total > 0) {
        onProgress(Math.round((event.loaded / event.total) * PERCENT));
      }
    });
    request.addEventListener("load", () => {
      if (request.status >= OK_FIRST && request.status <= OK_LAST) {
        resolve();
      } else {
        reject(new Error(`the upload PUT answered ${request.status}`));
      }
    });
    request.addEventListener("error", () => {
      reject(new Error("the upload PUT did not reach the server"));
    });
    request.addEventListener("abort", () => {
      reject(new DOMException("the upload was cancelled", "AbortError"));
    });
    signal.addEventListener("abort", () => {
      request.abort();
    });
    request.send(file);
  });
};

export type { PutFile };
export { putWithProgress };
