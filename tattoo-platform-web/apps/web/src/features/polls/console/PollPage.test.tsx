import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderAsMember } from "@/testing/session.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { held, json, onceThen, pause, stubApi } from "@/testing/stubApi.ts";

import { CLIENT_ID, CLOSED, DRAFT, FINE_LINE, OPEN, POLL_ID, RESULTS } from "./pollFixtures.ts";
import { PollPage } from "./PollPage.tsx";

const PATH = `/app/polls/${POLL_ID}`;
const RESULTS_KEY = `GET /polls/${POLL_ID}/results`;

function Page(): ReactElement {
  return <PollPage pollId={POLL_ID} />;
}

function show(poll: typeof DRAFT, routes: Routes = {}): ReturnType<typeof stubApi> {
  const seen = stubApi({
    "GET /polls": json(200, { items: [poll] }),
    "GET /styles": json(200, { items: [] }),
    [RESULTS_KEY]: json(200, RESULTS),
    ...routes,
  });
  renderAsMember("artist", Page, PATH);
  return seen;
}

/** The style select of an option, and what it offers and shows. */
function styleSelect(number: number): Promise<HTMLSelectElement> {
  return screen.findByLabelText<HTMLSelectElement>(m.poll_editor_style_label({ number }));
}

function offered(select: HTMLSelectElement): (string | null)[] {
  return Array.from(select.options, ({ textContent }) => textContent);
}

function shown(select: HTMLSelectElement): string | null | undefined {
  return select.selectedOptions[0]?.textContent;
}

describe(PollPage, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("opens a draft in the editor, with its question and options, and no results", async () => {
    expect.assertions(4);

    const seen = show(DRAFT);

    const question = await screen.findByLabelText<HTMLInputElement>(m.poll_editor_question_label());

    expect(question.value).toBe(DRAFT.question);
    expect(screen.getByLabelText<HTMLInputElement>(m.poll_editor_option_label({ number: 2 })).value).toBe("Cobras");
    expect(screen.queryByText(m.poll_voters_title())).toBeNull();
    expect(seen.some(({ key }) => key === RESULTS_KEY)).toBe(false);
  });

  it("saves a draft with a PUT of the whole poll, keeping the closing time it had", async () => {
    expect.hasAssertions();

    const closesAt = "2026-12-30T10:00:00Z";
    const seen = show({ ...DRAFT, closesAt }, { [`PUT /polls/${POLL_ID}`]: json(200, DRAFT) });
    fireEvent.change(await screen.findByLabelText(m.poll_editor_question_label()), { target: { value: "Outra?" } });
    fireEvent.click(screen.getByRole("button", { name: m.poll_editor_save() }));

    await waitFor(() => {
      expect(seen.find(({ key }) => key === `PUT /polls/${POLL_ID}`)?.body).toStrictEqual({
        question: "Outra?",
        options: [{ label: "Rosas" }, { label: "Cobras", styleId: DRAFT.options[1]?.styleId }],
        closesAt,
      });
    });
  });

  it("says a poll that is no longer a draft cannot be saved", async () => {
    expect.assertions(1);

    show(DRAFT, { [`PUT /polls/${POLL_ID}`]: json(409, { code: "poll_not_draft", message: "x" }) });
    fireEvent.click(await screen.findByRole("button", { name: m.poll_editor_save() }));

    await expect(screen.findByText(m.poll_error_not_draft())).resolves.toBeDefined();
  });

  it("shows a style the list no longer names as archived, and saves once another choice is made", async () => {
    expect.hasAssertions();

    const seen = show(DRAFT, { [`PUT /polls/${POLL_ID}`]: json(200, DRAFT) });
    const select = await styleSelect(2);

    await waitFor(() => {
      expect(shown(select)).toBe(m.poll_editor_style_archived());
    });

    expect(select.value).toBe(FINE_LINE);
    expect(offered(await styleSelect(1))).toStrictEqual([m.poll_editor_style_none()]);

    fireEvent.change(select, { target: { value: "" } });

    expect(offered(select)).toStrictEqual([m.poll_editor_style_none()]);

    fireEvent.click(screen.getByRole("button", { name: m.poll_editor_save() }));
    await waitFor(() => {
      expect(seen.find(({ key }) => key === `PUT /polls/${POLL_ID}`)?.body).toStrictEqual({
        question: DRAFT.question,
        options: [{ label: "Rosas" }, { label: "Cobras" }],
      });
    });
  });

  it("marks an archived style the list still names", async () => {
    expect.hasAssertions();

    show(DRAFT, {
      "GET /styles": json(200, { items: [{ id: FINE_LINE, name: "Fineline", position: 0, archived: true }] }),
    });
    const select = await styleSelect(2);

    await waitFor(() => {
      expect(shown(select)).toBe(m.post_tags_archived({ name: "Fineline" }));
    });

    expect(offered(select)).not.toContain(m.poll_editor_style_archived());
  });

  it("calls no style archived while the list is loading", async () => {
    expect.hasAssertions();

    const styles = held();
    show(DRAFT, { "GET /styles": styles.handler });
    const select = await styleSelect(2);

    expect(offered(select)).toStrictEqual([m.poll_editor_style_none()]);

    styles.release(Response.json({ items: [] }));

    await waitFor(() => {
      expect(shown(select)).toBe(m.poll_editor_style_archived());
    });
  });

  it("calls no style archived when the list could not be loaded", async () => {
    expect.hasAssertions();

    const seen = show(DRAFT, { "GET /styles": json(403, { code: "forbidden", message: "x" }) });
    const select = await styleSelect(2);

    await waitFor(() => {
      expect(seen.some(({ key }) => key === "GET /styles")).toBe(true);
    });
    await pause(50);

    expect(offered(select)).toStrictEqual([m.poll_editor_style_none()]);
  });

  it("opens a draft on request", async () => {
    expect.hasAssertions();

    const seen = show(DRAFT, { [`POST /polls/${POLL_ID}/open`]: json(200, OPEN) });
    fireEvent.click(await screen.findByRole("button", { name: m.poll_open() }));

    await waitFor(() => {
      expect(seen.some(({ key }) => key === `POST /polls/${POLL_ID}/open`)).toBe(true);
    });
  });

  it("shows an open poll without an editor: the link, the results and who voted", async () => {
    expect.assertions(4);

    show(OPEN);
    const voters = await screen.findByRole("list", { name: m.poll_voters_title() });

    expect(screen.queryByLabelText(m.poll_editor_question_label())).toBeNull();
    expect(screen.getByRole("button", { name: m.poll_link_copy() })).toBeDefined();
    expect(within(voters).getAllByRole("listitem")).toHaveLength(2);
    expect(screen.getByRole("button", { name: m.poll_close() })).toBeDefined();
  });

  it("copies the public poll page's address, and shows it to copy by hand", async () => {
    expect.assertions(2);

    const writeText = vi.fn<(text: string) => Promise<void>>(async () => {
      await Promise.resolve();
    });
    vi.stubGlobal("navigator", { clipboard: { writeText } });
    show(OPEN);
    fireEvent.click(await screen.findByRole("button", { name: m.poll_link_copy() }));

    await expect(screen.findByText(m.poll_link_copied())).resolves.toBeDefined();
    expect(writeText.mock.calls).toStrictEqual([[`${globalThis.location.origin}/demo/poll/${POLL_ID}`]]);
  });

  it("offers 'Adicionar como cliente' only to the voter who is not a client yet", async () => {
    expect.assertions(4);

    show(OPEN);
    const voters = await screen.findByRole("list", { name: m.poll_voters_title() });
    const add = within(voters).getAllByRole("button", { name: m.poll_voter_add() });
    const client = within(voters).getByRole("link", { name: m.poll_voter_client() });

    expect(add).toHaveLength(1);
    expect(add[0]?.closest("li")?.textContent).toContain("Ana");
    expect(client.closest("li")?.textContent).toContain("Rui");
    expect(client.getAttribute("href")).toBe(`/app/clients/${CLIENT_ID}`);
  });

  it("makes the voter a client by their handle, then reads the results again", async () => {
    expect.hasAssertions();

    const [ana, rui] = RESULTS.voters;
    const seen = show(OPEN, {
      [`POST /polls/${POLL_ID}/voters/ana.tattoo/client`]: json(201, { id: CLIENT_ID, name: "Ana" }),
      [RESULTS_KEY]: onceThen(
        json(200, RESULTS),
        json(200, { ...RESULTS, voters: [{ ...ana, clientId: CLIENT_ID }, rui] }),
      ),
    });
    fireEvent.click(await screen.findByRole("button", { name: m.poll_voter_add() }));

    await waitFor(() => {
      expect(screen.queryByRole("button", { name: m.poll_voter_add() })).toBeNull();
    });

    expect(seen.filter(({ key }) => key === RESULTS_KEY).length).toBeGreaterThanOrEqual(2);
  });

  it("closes an open poll after asking", async () => {
    expect.hasAssertions();

    const seen = show(OPEN, { [`POST /polls/${POLL_ID}/close`]: json(200, CLOSED) });
    fireEvent.click(await screen.findByRole("button", { name: m.poll_close() }));
    fireEvent.click(await screen.findByRole("button", { name: m.poll_close_confirm() }));

    await waitFor(() => {
      expect(seen.some(({ key }) => key === `POST /polls/${POLL_ID}/close`)).toBe(true);
    });
  });

  it("says in the dialog when closing the poll failed, and keeps it open", async () => {
    expect.assertions(2);

    show(OPEN, { [`POST /polls/${POLL_ID}/close`]: json(500, { code: "internal", message: "x" }) });
    fireEvent.click(await screen.findByRole("button", { name: m.poll_close() }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: m.poll_close_confirm() }));

    await expect(within(dialog).findByText(m.poll_close_failed())).resolves.toBeDefined();
    expect(within(dialog).getByRole("button", { name: m.poll_close_confirm() })).toBeDefined();
  });

  it("shows a closed poll's results with no way to open, close or edit it", async () => {
    expect.assertions(4);

    show(CLOSED);
    await screen.findByRole("list", { name: m.poll_voters_title() });

    expect(screen.queryByRole("button", { name: m.poll_open() })).toBeNull();
    expect(screen.queryByRole("button", { name: m.poll_close() })).toBeNull();
    expect(screen.queryByLabelText(m.poll_editor_question_label())).toBeNull();
    expect(screen.queryByRole("button", { name: m.poll_link_copy() })).toBeNull();
  });

  it("says when the studio has no such poll", async () => {
    expect.assertions(1);

    show(OPEN, { "GET /polls": json(200, { items: [] }) });

    await expect(screen.findByText(m.poll_error_not_found())).resolves.toBeDefined();
  });

  it("tells a guest the polls are not theirs", async () => {
    expect.assertions(1);

    const seen = stubApi({});
    renderAsMember("guest", Page, PATH);

    await screen.findByText(m.forbidden_for_guest());

    expect(seen).toHaveLength(0);
  });
});
