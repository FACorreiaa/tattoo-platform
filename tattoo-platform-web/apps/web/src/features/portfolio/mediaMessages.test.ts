import { describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

describe("the unsupported image message", () => {
  // Lossless WebP, and lossy WebP with lossless alpha, are refused as unsupported (R2e, R2g):
  // the message must not recommend the format it has just refused.
  it.each(["pt-PT", "en", "es"] as const)("recommends only JPEG or PNG (%s)", (locale) => {
    expect.assertions(3);

    const text = m.media_failed_unsupported({}, { locale });

    expect(text).toContain("JPEG");
    expect(text).toContain("PNG");
    expect(text).not.toContain("WebP");
  });
});
