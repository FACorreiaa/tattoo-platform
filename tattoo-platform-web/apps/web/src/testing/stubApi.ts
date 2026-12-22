import { vi } from "vite-plus/test";

/** Answers one request. Called afresh each time, so a body can be read more than once across calls. */
type Handler = (request: Request) => Response | Promise<Response>;

/** Handlers keyed by `"METHOD /path"`, the path as the API sees it (without the `/api` prefix). */
type Routes = Readonly<Record<string, Handler>>;

interface SeenRequest {
  key: string;
  body: unknown;
  /** The request's own query string, such as `?q=ana`; empty when there is none. */
  query: string;
  /** `location.search` at the moment the request was sent. */
  search: string;
}

const NOT_FOUND = 404;
const NO_CONTENT = 204;

function json(status: number, body: unknown): Handler {
  return () => Response.json(body, { status });
}

/** A request that never gets an answer, as `fetch` fails with no network. */
function offline(): Promise<Response> {
  return Promise.reject(new TypeError("Failed to fetch"));
}

function empty(status = NO_CONTENT): Handler {
  return () => new Response(undefined, { status });
}

async function readBody(request: Request): Promise<unknown> {
  const text = await request.clone().text();
  return text === "" ? undefined : JSON.parse(text);
}

/** Answers `first` once, then `after` on every later call: a failure that a retry gets past. */
function onceThen(first: Handler, after: Handler): Handler {
  let calls = 0;
  return (request) => {
    calls += 1;
    return calls === 1 ? first(request) : after(request);
  };
}

/** A handler whose response waits until the test calls `release`, to see what shows in the meantime. */
function held(): { handler: Handler; release: (response: Response) => void } {
  const waiting: ((response: Response) => void)[] = [];
  // oxlint-disable-next-line promise/avoid-new -- the one way to hold a response until the test lets it go
  const answer = new Promise<Response>((resolve) => {
    waiting.push(resolve);
  });
  return {
    handler: () => answer,
    release: (response) => {
      for (const resolve of waiting) {
        resolve(response);
      }
    },
  };
}

/**
 * A handler that waits until the test calls `open`, then answers every call, those already waiting
 * included, with a fresh response from `answer`: unlike `held`, several requests can each read a body.
 */
function gated(answer: Handler): { handler: Handler; open: () => void } {
  const waiting: (() => void)[] = [];
  // oxlint-disable-next-line promise/avoid-new -- the one way to hold responses until the test lets them go
  const opened = new Promise<void>((resolve) => {
    waiting.push(resolve);
  });
  return {
    handler: async (request) => {
      await opened;
      return answer(request);
    },
    open: () => {
      for (const resolve of waiting) {
        resolve();
      }
    },
  };
}

/** Resolves after `ms` of real time: for proving that nothing more happens meanwhile, such as a loop. */
async function pause(ms: number): Promise<void> {
  // oxlint-disable-next-line promise/avoid-new -- the one way to let real time pass in a test
  await new Promise<void>((resolve) => {
    setTimeout(resolve, ms);
  });
}

/**
 * Replaces the global fetch with a table of handlers. No network: an unlisted route answers 404 so a
 * test fails loudly instead of hanging. Undo with `vi.unstubAllGlobals()`.
 */
function stubApi(routes: Routes): SeenRequest[] {
  const seen: SeenRequest[] = [];
  vi.stubGlobal("fetch", async (request: Request) => {
    const url = new URL(request.url);
    const key = `${request.method} ${url.pathname.replace(/^\/api/u, "")}`;
    seen.push({ key, body: await readBody(request), query: url.search, search: globalThis.location.search });
    const handler = routes[key];
    return handler === undefined
      ? Response.json({ code: "not_stubbed", message: key }, { status: NOT_FOUND })
      : handler(request);
  });
  return seen;
}

export type { Handler, Routes, SeenRequest };
export { empty, gated, held, json, offline, onceThen, pause, stubApi };
