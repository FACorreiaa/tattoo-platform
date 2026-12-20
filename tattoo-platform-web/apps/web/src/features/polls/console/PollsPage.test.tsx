import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderAsMember } from "@/testing/session.tsx";
import { json, stubApi } from "@/testing/stubApi.ts";

import { DRAFT, FINE_LINE as FINE_STYLE_ID, OPEN, POLL_ID } from "./pollFixtures.ts";
import { PollsPage } from "./PollsPage.tsx";

const STYLES = { items: [{ id: FINE_STYLE_ID, name: "Fine line", position: 0, archived: false }] };

function show(routes: Parameters<typeof stubApi>[0] = {}): ReturnType<typeof stubApi> {
  const seen = stubApi({
    "GET /polls": json(200, { items: [OPEN, { ...DRAFT, id: "p2", question: "Outra?" }] }),
    ...routes,
  });
  renderAsMember("artist", PollsPage, "/app/polls");
  return seen;
}

async function startNew(): Promise<void> {
  fireEvent.click(await screen.findByRole("button", { name: m.polls_new() }));
}

describe(PollsPage, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("tells a guest the polls are not theirs, and asks the API nothing", async () => {
    expect.assertions(2);

    const seen = stubApi({});
    renderAsMember("guest", PollsPage, "/app/polls");

    await expect(screen.findByText(m.forbidden_for_guest())).resolves.toBeDefined();
    expect(seen).toHaveLength(0);
  });

  it("lists the polls with their state, each linking to its page", async () => {
    expect.assertions(3);

    show();
    const link = await screen.findByRole("link", { name: OPEN.question });

    expect(link.getAttribute("href")).toBe(`/app/polls/${POLL_ID}`);
    expect(screen.getByText(m.polls_state_open())).toBeDefined();
    expect(screen.getByText(m.polls_state_draft())).toBeDefined();
  });

  it("says what a poll is when there are none", async () => {
    expect.assertions(1);

    stubApi({ "GET /polls": json(200, { items: [] }) });
    renderAsMember("owner", PollsPage, "/app/polls");

    await expect(screen.findByText(m.polls_empty())).resolves.toBeDefined();
  });

  describe("the editor for a new poll", () => {
    it("starts with two options and offers a sixth, not a seventh", async () => {
      expect.assertions(3);

      show({ "GET /styles": json(200, STYLES) });
      await startNew();

      expect(screen.getAllByRole("textbox", { name: /^Opção \d$/u })).toHaveLength(2);

      for (let count = 2; count < 6; count += 1) {
        fireEvent.click(screen.getByRole("button", { name: m.poll_editor_add_option() }));
      }

      expect(screen.getAllByRole("textbox", { name: /^Opção \d$/u })).toHaveLength(6);
      expect(screen.getByRole<HTMLButtonElement>("button", { name: m.poll_editor_add_option() }).disabled).toBe(true);
    });

    it("will not drop below two options", async () => {
      expect.assertions(1);

      show();
      await startNew();

      expect(screen.queryAllByRole("button", { name: /^Tirar a opção/u })).toHaveLength(0);
    });

    it("sends nothing and says why when the question or an option is empty", async () => {
      expect.assertions(4);

      const seen = show();
      await startNew();
      fireEvent.click(screen.getByRole("button", { name: m.poll_editor_create() }));

      await expect(screen.findByText(m.poll_error_question())).resolves.toBeDefined();
      expect(screen.getAllByText(m.poll_error_option_label())).toHaveLength(2);

      fireEvent.change(screen.getByLabelText(m.poll_editor_question_label()), { target: { value: "Qual?" } });
      fireEvent.change(screen.getByLabelText(m.poll_editor_option_label({ number: 1 })), {
        target: { value: "Rosas" },
      });
      fireEvent.click(screen.getByRole("button", { name: m.poll_editor_create() }));

      await expect(screen.findAllByText(m.poll_error_option_label())).resolves.toHaveLength(1);
      expect(seen.filter(({ key }) => key === "POST /polls")).toHaveLength(0);
    });

    it("creates the draft with the options in order and the style an option stands for", async () => {
      expect.hasAssertions();

      const seen = show({
        "GET /styles": json(200, STYLES),
        "POST /polls": json(201, DRAFT),
        [`GET /polls`]: json(200, { items: [DRAFT] }),
      });
      await startNew();
      fireEvent.change(screen.getByLabelText(m.poll_editor_question_label()), { target: { value: " Qual? " } });
      fireEvent.change(screen.getByLabelText(m.poll_editor_option_label({ number: 1 })), {
        target: { value: "Rosas" },
      });
      fireEvent.change(screen.getByLabelText(m.poll_editor_option_label({ number: 2 })), {
        target: { value: "Cobras" },
      });
      await screen.findAllByRole("option", { name: "Fine line" });
      fireEvent.change(screen.getByLabelText(m.poll_editor_style_label({ number: 2 })), {
        target: { value: FINE_STYLE_ID },
      });
      fireEvent.click(screen.getByRole("button", { name: m.poll_editor_create() }));

      await waitFor(() => {
        expect(seen.some(({ key }) => key === "POST /polls")).toBe(true);
      });

      expect(seen.find(({ key }) => key === "POST /polls")?.body).toStrictEqual({
        question: "Qual?",
        options: [{ label: "Rosas" }, { label: "Cobras", styleId: FINE_STYLE_ID }],
      });
    });

    it("shows the API's refusal of the options under the list", async () => {
      expect.assertions(1);

      show({ "POST /polls": json(422, { code: "invalid_poll_options", message: "x" }) });
      await startNew();
      fireEvent.change(screen.getByLabelText(m.poll_editor_question_label()), { target: { value: "Qual?" } });
      fireEvent.change(screen.getByLabelText(m.poll_editor_option_label({ number: 1 })), {
        target: { value: "Rosas" },
      });
      fireEvent.change(screen.getByLabelText(m.poll_editor_option_label({ number: 2 })), {
        target: { value: "Cobras" },
      });
      fireEvent.click(screen.getByRole("button", { name: m.poll_editor_create() }));

      await expect(screen.findByText(m.poll_error_options_count())).resolves.toBeDefined();
    });
  });
});
