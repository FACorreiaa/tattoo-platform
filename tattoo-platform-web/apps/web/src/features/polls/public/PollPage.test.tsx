import { cleanup, fireEvent, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Handler, Routes } from "@/testing/stubApi.ts";
import { json, onceThen, stubApi } from "@/testing/stubApi.ts";

import { PollPage } from "./PollPage.tsx";

const STUDIO_NAME = "Estúdio Tinta Demo";
const STUDIO = "GET /public/studios/demo";
const POLL = "GET /public/studios/demo/polls/poll-1";
const VOTE = "POST /public/studios/demo/polls/poll-1/vote";
const QUESTION = "Qual é o próximo flash?";

const studio = json(200, {
  slug: "demo",
  name: STUDIO_NAME,
  defaultLocale: "pt-PT",
  profile: { bio: "", links: [] },
  guestSpots: [],
});

function poll(overrides: Record<string, unknown> = {}): ReturnType<typeof json> {
  return json(200, {
    question: QUESTION,
    options: [
      { id: "o1", label: "Rosas" },
      { id: "o2", label: "Cobras" },
    ],
    state: "open",
    visitor: { known: false },
    ...overrides,
  });
}

/**
 * Answers 500 until `up` is called, then `after`. Not `onceThen`: under StrictMode the page asks twice
 * on mount, and both must fail.
 */
function downThenUp(after: Handler): { handler: Handler; up: () => void } {
  const state = { down: true };
  const down = json(500, { code: "internal", message: "x" });
  return {
    handler: (request) => (state.down ? down(request) : after(request)),
    up: () => {
      state.down = false;
    },
  };
}

function Page(): ReactElement {
  return <PollPage slug="demo" pollId="poll-1" />;
}

function Studio(): string {
  return "studio";
}

function visit(routes: Routes): ReturnType<typeof stubApi> {
  const seen = stubApi({ [STUDIO]: studio, ...routes });
  renderRoutes({ "/demo/poll/poll-1": Page, "/demo": Studio }, "/demo/poll/poll-1");
  return seen;
}

function votes(seen: ReturnType<typeof stubApi>): unknown[] {
  return seen.filter(({ key }) => key === VOTE).map(({ body }) => body);
}

async function choose(option: string): Promise<void> {
  fireEvent.click(await screen.findByRole("radio", { name: option }));
}

function submit(): void {
  fireEvent.click(screen.getByRole("button", { name: m.public_poll_submit() }));
}

function type(label: string, value: string): void {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

describe(PollPage, () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("asks the question with its options, and tells an unknown visitor who sees the vote", async () => {
    expect.assertions(5);

    visit({ [POLL]: poll() });

    await expect(screen.findByRole("heading", { level: 1, name: QUESTION })).resolves.toBeDefined();
    expect(screen.getAllByRole("radio").map((radio) => radio.getAttribute("aria-checked"))).toStrictEqual([
      "false",
      "false",
    ]);
    expect(screen.getByLabelText(m.public_poll_handle_label()).getAttribute("aria-describedby")).toBe(
      screen.getByText(m.public_poll_handle_hint()).id,
    );
    expect(screen.getByLabelText(m.public_poll_name_label())).toBeDefined();
    expect(screen.getByText(STUDIO_NAME)).toBeDefined();
  });

  it("votes with a handle and a name, then thanks and links to the studio", async () => {
    expect.assertions(4);

    const seen = visit({ [POLL]: poll(), [VOTE]: json(200, { optionId: "o2" }) });
    await choose("Cobras");
    type(m.public_poll_handle_label(), "@Ana.Silva ");
    type(m.public_poll_name_label(), " Ana ");
    submit();

    await expect(screen.findByRole("heading", { level: 1, name: m.public_poll_thanks_title() })).resolves.toBeDefined();
    expect(votes(seen)).toStrictEqual([{ optionId: "o2", handle: "@Ana.Silva", name: "Ana" }]);
    expect(
      screen.getByRole("link", { name: m.public_poll_studio_link({ studio: STUDIO_NAME }) }).getAttribute("href"),
    ).toBe("/demo");
    expect(screen.queryByRole("radio")).toBeNull();
  });

  it("leaves the name out of the vote when it is empty", async () => {
    expect.assertions(1);

    const seen = visit({ [POLL]: poll(), [VOTE]: json(200, { optionId: "o1" }) });
    await choose("Rosas");
    type(m.public_poll_handle_label(), "ana.silva");
    submit();
    await screen.findByRole("heading", { level: 1, name: m.public_poll_thanks_title() });

    expect(votes(seen)).toStrictEqual([{ optionId: "o1", handle: "ana.silva" }]);
  });

  it("asks for an option and a handle before sending anything", async () => {
    expect.assertions(3);

    const seen = visit({ [POLL]: poll() });
    await screen.findByRole("heading", { level: 1, name: QUESTION });
    submit();

    await expect(screen.findByText(m.public_poll_error_option())).resolves.toBeDefined();
    expect(screen.getByText(m.public_poll_error_handle())).toBeDefined();
    expect(votes(seen)).toStrictEqual([]);
  });

  it("shows a known visitor their name and no fields, and votes without a handle", async () => {
    expect.assertions(5);

    const seen = visit({
      [POLL]: poll({ visitor: { known: true, firstName: "Ana" } }),
      [VOTE]: json(200, { optionId: "o1" }),
    });

    await expect(screen.findByText(m.public_poll_voting_as({ name: "Ana" }))).resolves.toBeDefined();
    expect(screen.queryByLabelText(m.public_poll_handle_label())).toBeNull();
    expect(screen.queryByLabelText(m.public_poll_name_label())).toBeNull();

    await choose("Rosas");
    submit();

    await expect(screen.findByRole("heading", { level: 1, name: m.public_poll_thanks_title() })).resolves.toBeDefined();
    expect(votes(seen)).toStrictEqual([{ optionId: "o1" }]);
  });

  it("reloads the poll, now asking for a handle, when a known visitor's link died after the page loaded", async () => {
    expect.assertions(3);

    let answer = poll({ visitor: { known: true, firstName: "Ana" } });
    const seen = visit({
      [POLL]: (request) => answer(request),
      [VOTE]: () => {
        answer = poll();
        return Response.json({ code: "invalid_instagram", message: "x" }, { status: 422 });
      },
    });
    await choose("Rosas");
    submit();

    await expect(screen.findByLabelText(m.public_poll_handle_label())).resolves.toBeDefined();
    expect(screen.queryByText(m.public_poll_voting_as({ name: "Ana" }))).toBeNull();
    expect(votes(seen)).toStrictEqual([{ optionId: "o1" }]);
  });

  it("puts the API's refusal of the handle on the handle field, and lets the visitor try again", async () => {
    expect.assertions(3);

    const seen = visit({
      [POLL]: poll(),
      [VOTE]: onceThen(json(422, { code: "invalid_instagram", message: "x" }), json(200, { optionId: "o1" })),
    });
    await choose("Rosas");
    type(m.public_poll_handle_label(), "!!");
    submit();

    await expect(screen.findByText(m.public_poll_error_handle_invalid())).resolves.toBeDefined();
    expect(screen.getByLabelText(m.public_poll_handle_label()).getAttribute("aria-invalid")).toBe("true");

    type(m.public_poll_handle_label(), "ana.silva");
    submit();
    await screen.findByRole("heading", { level: 1, name: m.public_poll_thanks_title() });

    expect(votes(seen)).toHaveLength(2);
  });

  it.each([
    ["too_many_votes", 429, (): string => m.public_poll_error_too_many()],
    ["internal", 500, (): string => m.public_poll_error_failed()],
  ])("says so in words when the vote is answered %s", async (code, status, text) => {
    expect.assertions(2);

    visit({ [POLL]: poll(), [VOTE]: json(status, { code, message: "x" }) });
    await choose("Rosas");
    type(m.public_poll_handle_label(), "ana.silva");
    submit();

    const alert = await screen.findByRole("alert");

    expect(alert.textContent).toBe(text());
    expect(screen.getByRole("button", { name: m.public_poll_submit() })).toBeDefined();
  });

  it("shows a closed poll as closed, with no way to vote", async () => {
    expect.assertions(4);

    visit({ [POLL]: poll({ state: "closed" }) });

    await expect(screen.findByText(m.public_poll_closed())).resolves.toBeDefined();
    expect(screen.getByRole("heading", { level: 1, name: QUESTION })).toBeDefined();
    expect(screen.queryByRole("radio")).toBeNull();
    expect(screen.queryByRole("button", { name: m.public_poll_submit() })).toBeNull();
  });

  it("turns to closed when the poll closes between opening the page and voting", async () => {
    expect.assertions(2);

    visit({ [POLL]: poll(), [VOTE]: json(409, { code: "poll_closed", message: "x" }) });
    await choose("Rosas");
    type(m.public_poll_handle_label(), "ana.silva");
    submit();

    await expect(screen.findByText(m.public_poll_closed())).resolves.toBeDefined();
    expect(screen.queryByRole("radio")).toBeNull();
  });

  it("says a draft or unknown poll is not found", async () => {
    expect.assertions(1);

    visit({ [POLL]: json(404, { code: "poll_not_found", message: "x" }) });

    await expect(
      screen.findByRole("heading", { level: 1, name: m.public_poll_not_found_title() }),
    ).resolves.toBeDefined();
  });

  it("offers a retry when the poll cannot be loaded, and loads it then", async () => {
    expect.assertions(2);

    const api = downThenUp(poll());
    visit({ [POLL]: api.handler });

    await expect(screen.findByRole("heading", { level: 1, name: m.public_poll_failed_title() })).resolves.toBeDefined();

    api.up();
    fireEvent.click(screen.getByRole("button", { name: m.common_retry() }));

    await expect(screen.findByRole("heading", { level: 1, name: QUESTION })).resolves.toBeDefined();
  });
});
