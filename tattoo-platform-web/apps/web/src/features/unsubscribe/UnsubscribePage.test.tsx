import { cleanup, fireEvent, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { held, json, stubApi } from "@/testing/stubApi.ts";

import { UnsubscribePage } from "./UnsubscribePage.tsx";

const STUDIO = "Estúdio Tinta Demo";
const LINK = "/public/unsubscribe/tok-1";
const READY = { studioName: STUDIO, channel: "email", done: false };

function Page(): ReactElement {
  return <UnsubscribePage token="tok-1" />;
}

function visit(routes: Routes): ReturnType<typeof stubApi> {
  const seen = stubApi(routes);
  renderRoutes({ "/u/$token": Page }, "/u/tok-1");
  return seen;
}

function posts(seen: ReturnType<typeof stubApi>): number {
  return seen.filter(({ key }) => key === `POST ${LINK}`).length;
}

describe(UnsubscribePage, () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("names the studio and asks first, with nothing posted on load", async () => {
    expect.assertions(3);

    const seen = visit({ [`GET ${LINK}`]: json(200, READY) });

    await expect(
      screen.findByRole("heading", { level: 1, name: m.unsubscribe_question_email({ studio: STUDIO }) }),
    ).resolves.toBeDefined();
    expect(screen.getByRole("button", { name: m.unsubscribe_confirm() })).toBeDefined();
    expect(posts(seen)).toBe(0);
  });

  it("posts once on a double press, and says it is done", async () => {
    expect.assertions(2);

    const answer = held();
    const seen = visit({ [`GET ${LINK}`]: json(200, READY), [`POST ${LINK}`]: answer.handler });
    const button = await screen.findByRole("button", { name: m.unsubscribe_confirm() });
    fireEvent.click(button);
    fireEvent.click(button);
    answer.release(Response.json({ ...READY, done: true }));

    await expect(
      screen.findByRole("heading", { level: 1, name: m.unsubscribe_done_email({ studio: STUDIO }) }),
    ).resolves.toBeDefined();
    expect(posts(seen)).toBe(1);
  });

  it("says it is done straight away when the client already left", async () => {
    expect.assertions(2);

    const seen = visit({ [`GET ${LINK}`]: json(200, { ...READY, done: true }) });

    await expect(
      screen.findByRole("heading", { level: 1, name: m.unsubscribe_done_email({ studio: STUDIO }) }),
    ).resolves.toBeDefined();
    expect(posts(seen)).toBe(0);
  });

  it("says the link is not valid on 404", async () => {
    expect.assertions(1);

    visit({ [`GET ${LINK}`]: json(404, { code: "unsubscribe_not_found", message: "no" }) });

    await expect(screen.findByRole("heading", { level: 1, name: m.unsubscribe_invalid() })).resolves.toBeDefined();
  });

  it("offers a retry when the link could not be read", async () => {
    expect.assertions(1);

    visit({ [`GET ${LINK}`]: json(500, { code: "internal", message: "boom" }) });

    await expect(screen.findByRole("button", { name: m.common_retry() })).resolves.toBeDefined();
  });
});
