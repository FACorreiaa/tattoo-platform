import { describe, expect, it } from "vite-plus/test";

import { cn } from "./cn.ts";

describe(cn, () => {
  it("lets a later token class replace an earlier one in its group", () => {
    expect(cn("duration-fast", "duration-slow")).toBe("duration-slow");
    expect(cn("tracking-caps", "tracking-display")).toBe("tracking-display");
    expect(cn("bg-primary", "bg-muted")).toBe("bg-muted");
  });

  it("keeps a text size and a text colour together", () => {
    expect(cn("text-sm text-muted-foreground", "text-destructive")).toBe("text-sm text-destructive");
  });

  it("reads the extension colours as colours", () => {
    expect(cn("text-sm text-subtle-foreground", "text-primary-text")).toBe("text-sm text-primary-text");
    expect(cn("shadow-lg", "shadow-none")).toBe("shadow-none");
  });
});
