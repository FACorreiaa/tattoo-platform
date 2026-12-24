import { cleanup, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, pause, stubApi } from "@/testing/stubApi.ts";

import { VisitorFooter } from "./VisitorFooter.tsx";

vi.mock(import("./ConsentNotice.tsx"), () => {
  throw new Error("no such chunk");
});

const PAGE = "Página do estúdio";
/** Long enough for a chunk that was asked for to have failed. */
const SETTLE_MS = 800;

function Page(): ReactElement {
  return (
    <>
      <h1>{PAGE}</h1>
      <VisitorFooter slug="demo" studio={PAGE} />
    </>
  );
}

describe(VisitorFooter, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("asks for nothing, and leaves the page as it is, when the notice's chunk does not load", async () => {
    expect.assertions(2);

    const seen = stubApi({ "GET /public/studios/demo/visitor": json(200, { known: true, consent: "unasked" }) });
    renderRoutes({ "/demo": Page }, "/demo");
    await pause(SETTLE_MS);

    expect(seen.length).toBeGreaterThan(0);
    expect(screen.queryByRole("heading", { name: PAGE })).not.toBeNull();
  });
});
