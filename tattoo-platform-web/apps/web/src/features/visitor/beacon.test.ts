import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { beacon } from "./beacon.ts";

type SendBeacon = (url: string, data: Blob) => boolean;

/** Puts `send` where the browser's `navigator.sendBeacon` is (the test DOM has none). */
function stubSendBeacon(send: SendBeacon | undefined): void {
  Object.defineProperty(navigator, "sendBeacon", { configurable: true, value: send });
}

/** The one beacon sent: where to, as what content type, and its body read back as JSON. */
async function sent(send: ReturnType<typeof vi.fn<SendBeacon>>): Promise<{ url: string; type: string; body: unknown }> {
  const [call] = send.mock.calls;
  if (call === undefined || send.mock.calls.length !== 1) {
    throw new Error(`expected one beacon, saw ${send.mock.calls.length}`);
  }
  const [url, blob] = call;
  return { url, type: blob.type, body: JSON.parse(await blob.text()) };
}

describe(beacon, () => {
  afterEach(() => {
    Reflect.deleteProperty(navigator, "sendBeacon");
  });

  it("sends the signal to the studio's signals path as a JSON blob, never as text/plain", async () => {
    expect.assertions(1);

    const send = vi.fn<SendBeacon>(() => true);
    stubSendBeacon(send);

    beacon("demo", { kind: "post_view", postId: "40000000-0000-4000-8000-000000000001" });

    // Echo answers 415 to text/plain, which is what a plain string would be sent as.
    await expect(sent(send)).resolves.toStrictEqual({
      url: "/api/public/studios/demo/signals",
      type: "application/json",
      body: { kind: "post_view", postId: "40000000-0000-4000-8000-000000000001" },
    });
  });

  it("sends a style view with the style's id", async () => {
    expect.assertions(1);

    const send = vi.fn<SendBeacon>(() => true);
    stubSendBeacon(send);

    beacon("demo", { kind: "style_view", styleId: "s1" });

    await expect(sent(send)).resolves.toMatchObject({ body: { kind: "style_view", styleId: "s1" } });
  });

  it("does nothing where the browser has no sendBeacon", () => {
    expect.assertions(1);

    stubSendBeacon(undefined);

    expect(() => {
      beacon("demo", { kind: "style_view", styleId: "s1" });
    }).not.toThrow();
  });
});
