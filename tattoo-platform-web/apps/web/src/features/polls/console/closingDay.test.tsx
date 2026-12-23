import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderAsMember } from "@/testing/session.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { held, json, stubApi } from "@/testing/stubApi.ts";

import { DRAFT, OPEN, POLL_ID, RESULTS } from "./pollFixtures.ts";
import { PollPage } from "./PollPage.tsx";

function Page(): ReactElement {
  return <PollPage pollId={POLL_ID} />;
}

function show(poll: typeof DRAFT, routes: Routes = {}): ReturnType<typeof stubApi> {
  const seen = stubApi({
    "GET /polls": json(200, { items: [poll] }),
    "GET /styles": json(200, { items: [] }),
    [`GET /polls/${POLL_ID}/results`]: json(200, RESULTS),
    ...routes,
  });
  renderAsMember("artist", Page, `/app/polls/${POLL_ID}`);
  return seen;
}

describe("the last day to vote", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("shows the last day of a draft, and saves another", async () => {
    expect.hasAssertions();

    const seen = show({ ...DRAFT, closesOn: "2026-12-30" }, { [`PUT /polls/${POLL_ID}`]: json(200, DRAFT) });
    const day = await screen.findByLabelText<HTMLInputElement>(m.poll_editor_closes_on_label());

    expect(day.value).toBe("2026-12-30");

    fireEvent.change(day, { target: { value: "2027-01-03" } });
    fireEvent.click(screen.getByRole("button", { name: m.poll_editor_save() }));

    await waitFor(() => {
      expect(seen.find(({ key }) => key === `PUT /polls/${POLL_ID}`)?.body).toHaveProperty("closesOn", "2027-01-03");
    });
  });

  it("says at the day itself when the API refuses it", async () => {
    expect.assertions(2);

    show(DRAFT, { [`PUT /polls/${POLL_ID}`]: json(422, { code: "invalid_poll_closes_on", message: "" }) });
    const day = await screen.findByLabelText(m.poll_editor_closes_on_label());
    fireEvent.change(day, { target: { value: "2020-01-03" } });
    fireEvent.click(screen.getByRole("button", { name: m.poll_editor_save() }));

    await expect(screen.findByText(m.poll_error_closes_on_range())).resolves.toBeDefined();

    expect(day.getAttribute("aria-invalid")).toBe("true");
  });

  it("sends nothing while the day is only part-typed", async () => {
    expect.assertions(2);

    const seen = show(DRAFT);
    const day = await screen.findByLabelText<HTMLInputElement>(m.poll_editor_closes_on_label());
    // What a browser reports for "30/12/aaaa": an empty value that is not valid.
    day.setCustomValidity("part-typed");
    fireEvent.click(screen.getByRole("button", { name: m.poll_editor_save() }));

    await expect(screen.findByText(m.poll_error_closes_on_partial())).resolves.toBeDefined();

    expect(seen.some(({ key }) => key.startsWith("PUT "))).toBe(false);
  });

  it("cannot be opened with unsaved changes, which opening would lose", async () => {
    expect.assertions(4);

    show(DRAFT, { [`PUT /polls/${POLL_ID}`]: json(200, DRAFT) });
    fireEvent.change(await screen.findByLabelText(m.poll_editor_closes_on_label()), {
      target: { value: "2027-01-03" },
    });

    expect(screen.getByRole("button", { name: m.poll_open() })).toHaveProperty("disabled", true);
    expect(screen.getByText(m.poll_open_unsaved())).toBeDefined();

    fireEvent.click(screen.getByRole("button", { name: m.poll_editor_save() }));

    await expect(screen.findByText(m.poll_open_hint())).resolves.toBeDefined();

    expect(screen.getByRole("button", { name: m.poll_open() })).toHaveProperty("disabled", false);
  });

  it("still counts as unsaved what was changed while a save was on its way", async () => {
    expect.hasAssertions();

    const save = held();
    const seen = show(DRAFT, { [`PUT /polls/${POLL_ID}`]: save.handler });
    const day = await screen.findByLabelText(m.poll_editor_closes_on_label());
    fireEvent.change(day, { target: { value: "2027-01-03" } });
    fireEvent.click(screen.getByRole("button", { name: m.poll_editor_save() }));
    await waitFor(() => {
      expect(seen.some(({ key }) => key.startsWith("PUT "))).toBe(true);
    });
    fireEvent.change(day, { target: { value: "2027-01-10" } });
    const reads = seen.filter(({ key }) => key === "GET /polls").length;
    save.release(Response.json(DRAFT));
    await vi.waitUntil(() => seen.filter(({ key }) => key === "GET /polls").length > reads);

    // The hint of a draft that can be opened never comes back.
    await expect(screen.findByText(m.poll_open_hint(), {}, { timeout: 300 })).rejects.toThrow(m.poll_open_hint());

    expect(screen.getByRole("button", { name: m.poll_open() })).toHaveProperty("disabled", true);
  });

  it("cannot be opened with a day that is only part-typed", async () => {
    expect.assertions(1);

    show(DRAFT);
    const day = await screen.findByLabelText<HTMLInputElement>(m.poll_editor_closes_on_label());
    Object.defineProperty(day, "validity", { value: { badInput: true } });
    fireEvent.blur(day);

    expect(screen.getByRole("button", { name: m.poll_open() })).toHaveProperty("disabled", true);
  });

  it("drops the reason a poll could not be opened once the draft is edited", async () => {
    expect.assertions(2);

    show(DRAFT, { [`POST /polls/${POLL_ID}/open`]: json(422, { code: "invalid_poll_closes_on", message: "" }) });
    fireEvent.click(await screen.findByRole("button", { name: m.poll_open() }));

    await expect(screen.findByText(m.poll_error_closes_on_range())).resolves.toBeDefined();

    fireEvent.change(screen.getByLabelText(m.poll_editor_closes_on_label()), { target: { value: "2027-01-03" } });

    expect(screen.queryByText(m.poll_error_closes_on_range())).toBeNull();
  });

  it("says until when an open poll takes votes", async () => {
    expect.assertions(1);

    show({ ...OPEN, closesOn: "2027-01-03" });

    await expect(screen.findByText(m.poll_closes_on({ date: "3 de janeiro de 2027" }))).resolves.toBeDefined();
  });
});
