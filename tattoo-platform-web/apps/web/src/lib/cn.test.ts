import { describe, expect, it } from "vite-plus/test";

import { cn } from "./cn.ts";

describe(cn, () => {
  it("lets a later token class replace an earlier one in its group", () => {
    expect(cn("duration-fast", "duration-slow")).toBe("duration-slow");
    expect(cn("tracking-caps", "tracking-display")).toBe("tracking-display");
    expect(cn("bg-accent", "bg-surface-raised")).toBe("bg-surface-raised");
  });

  it("keeps a text size and a text colour together", () => {
    expect(cn("text-sm text-fg-muted", "text-danger")).toBe("text-sm text-danger");
  });

  it("reads shadow-overlay as a shadow, not a shadow colour", () => {
    expect(cn("shadow-overlay", "shadow-none")).toBe("shadow-none");
  });
});
