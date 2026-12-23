import { cleanup, fireEvent, screen, waitFor, waitForElementToBeRemoved, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import type { StyleGroupList } from "@/features/styles/groupsQueries.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Handler, Routes, SeenRequest } from "@/testing/stubApi.ts";
import { empty, held, json, onceThen, stubApi } from "@/testing/stubApi.ts";

import { IntakeRulesForm } from "./IntakeRulesForm.tsx";
import type { IntakeRules } from "./rulesQueries.ts";

const READ = "GET /intake/rules";
const SAVE = "PUT /intake/rules";
/** A failed read is sent once more, a second later, before the form says so. */
const AFTER_A_RETRY = { timeout: 3000 };
const GROUPS = "GET /style-groups";

const RULES: IntakeRules = {
  excludedStyleIds: ["fine"],
  excludedZones: ["fingers"],
  acceptsCoverUps: true,
  minSessionCents: 6000,
  replyDays: 2,
  budgetOptionsCents: [8000, 15_000],
  privacyText: "Guardamos o pedido.",
};

type Group = StyleGroupList["items"][number];

const FAILS = empty(500);
const READY = json(200, RULES);

function value(id: string, name: string, archived = false): StyleGroupList["ungrouped"][number] {
  return { id, name, archived, position: 0 };
}

function group(id: string, values: StyleGroupList["ungrouped"], patch: Partial<Group> = {}): Group {
  return { id, name: `Grupo ${id}`, target: "post", archived: false, position: 0, values, ...patch };
}

const FINE = value("fine", "Fineline");
const BLACK = value("black", "Blackwork");
const CATALOGUE: StyleGroupList = {
  items: [
    group("estilo", [FINE, BLACK, value("old", "Tribal", true)]),
    group("foto", [value("healed", "Cicatrizada")], { target: "photo" }),
    group("antigo", [value("lost", "Perdido")], { archived: true }),
  ],
  ungrouped: [value("loose", "Sem casa")],
};

function Section(): ReactElement {
  return <IntakeRulesForm studioSlug="demo" />;
}

function show(routes: Routes = {}): SeenRequest[] {
  const seen = stubApi({ [READ]: json(200, RULES), [GROUPS]: json(200, CATALOGUE), ...routes });
  renderRoutes({ "/app/studio": Section }, "/app/studio");
  return seen;
}

async function open(answer: Handler = json(200, RULES)): Promise<SeenRequest[]> {
  const seen = show({ [SAVE]: answer });
  await screen.findByRole("button", { name: m.rules_save() });
  return seen;
}

function type(label: string, text: string): void {
  fireEvent.change(screen.getByLabelText(label), { target: { value: text } });
}

function save(): void {
  fireEvent.click(screen.getByRole("button", { name: m.rules_save() }));
}

function sent(seen: SeenRequest[]): unknown[] {
  return seen.filter(({ key }) => key === SAVE).map(({ body }) => body);
}

/** The words that describe the field `label`: its message, or its help. */
function describedBy(label: string): string | null | undefined {
  const id = screen.getByLabelText(label).getAttribute("aria-describedby") ?? "";
  return document.querySelector(`[id="${id}"]`)?.textContent;
}

/** What is said to be wrong with the group `label` as a whole. */
function alertIn(label: string): string | null {
  return within(screen.getByRole("group", { name: label })).getByRole("alert").textContent;
}

describe(IntakeRulesForm, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("cannot save before the rules have loaded", async () => {
    expect.assertions(2);

    const rules = held();
    show({ [READ]: rules.handler });
    await screen.findByText(m.common_loading());

    expect(screen.queryByRole("button", { name: m.rules_save() })).toBeNull();

    rules.release(Response.json(RULES));

    await expect(screen.findByRole("button", { name: m.rules_save() })).resolves.toBeDefined();
  });

  it("says that the rules could not be loaded, and loads them again", async () => {
    expect.assertions(2);

    show({ [READ]: onceThen(FAILS, onceThen(FAILS, READY)) });
    await screen.findByText(m.rules_failed(), {}, AFTER_A_RETRY);

    expect(screen.queryByRole("button", { name: m.rules_save() })).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: m.common_retry() }));

    await expect(screen.findByRole("button", { name: m.rules_save() })).resolves.toBeDefined();
  });

  it("opens the form in a new tab, and says so, so that rules not saved yet stay", async () => {
    expect.assertions(2);

    await open();
    const link = screen.getByRole("link", { name: `${m.inbox_form_link()} ${m.inbox_form_new_tab()}` });

    expect(link.getAttribute("href")).toBe("/demo/intake");
    expect(link.getAttribute("target")).toBe("_blank");
  });

  it("offers the active post styles under their groups", async () => {
    expect.assertions(2);

    await open();
    const styles = screen.getByRole("group", { name: m.rules_styles() });

    expect(
      within(styles)
        .getAllByRole("checkbox")
        .map((box) => box.closest("label")?.textContent),
    ).toStrictEqual(["Fineline", "Blackwork", "Sem casa"]);
    expect(within(styles).getByRole("group", { name: "Grupo estilo" })).toBeDefined();
  });

  it("sends every rule, the changed and the untouched, and says that they are saved", async () => {
    expect.assertions(2);

    const seen = await open();
    fireEvent.click(screen.getByRole("checkbox", { name: "Blackwork" }));
    fireEvent.click(screen.getByRole("checkbox", { name: m.intake_zone_ribs() }));
    type(m.rules_minimum(), "80,50");
    type(m.rules_budget({ number: "1" }), "90.50");
    save();
    const said = await screen.findByText(m.rules_saved());

    expect(said.tagName).toBe("OUTPUT");
    expect(sent(seen)).toStrictEqual([
      {
        excludedStyleIds: ["fine", "black"],
        excludedZones: ["ribs", "fingers"],
        acceptsCoverUps: true,
        minSessionCents: 8050,
        replyDays: 2,
        budgetOptionsCents: [9050, 15_000],
        privacyText: "Guardamos o pedido.",
      },
    ]);
  });

  it("sends once for a double tap", async () => {
    expect.assertions(1);

    const seen = await open();
    save();
    save();
    await screen.findByText(m.rules_saved());

    expect(sent(seen)).toHaveLength(1);
  });

  it("keeps what is typed while a save is on its way, and does not call it saved", async () => {
    expect.assertions(3);

    const answer = held();
    const seen = await open(answer.handler);
    save();
    type(m.rules_privacy(), "Mais uma frase.");
    answer.release(Response.json(RULES));
    await waitForElementToBeRemoved(() => document.querySelector("button[aria-busy]"));

    expect(screen.getByLabelText<HTMLTextAreaElement>(m.rules_privacy()).value).toBe("Mais uma frase.");
    expect(screen.queryByText(m.rules_saved())).toBeNull();
    expect(sent(seen)).toHaveLength(1);
  });

  it("says on the field what is wrong, goes to it, and sends nothing", async () => {
    expect.assertions(3);

    const seen = await open();
    type(m.rules_budget({ number: "2" }), "70");
    save();
    const field = screen.getByLabelText(m.rules_budget({ number: "2" }));
    await waitFor(() => {
      expect(document.activeElement).toBe(field);
    });

    expect(describedBy(m.rules_budget({ number: "2" }))).toBe(m.rules_error_budget_order());
    expect(sent(seen)).toStrictEqual([]);
  });

  it("says which standard amounts blank fields give, for the minimum typed", async () => {
    expect.assertions(1);

    await open();
    type(m.rules_minimum(), "50");
    const hint = m.rules_budgets_standard({ first: "50 €", second: "100 €", third: "200 €" });

    expect(screen.getByText(hint)).toBeDefined();
  });

  it.each<[string, () => string | null | undefined, () => string]>([
    [
      "invalid_minimum",
      () => describedBy(m.rules_minimum()),
      () => m.rules_error_minimum({ max: "10\u00A0000\u00A0€" }),
    ],
    ["invalid_reply_days", () => describedBy(m.rules_reply_days()), () => m.rules_error_reply_days()],
    ["invalid_privacy_text", () => describedBy(m.rules_privacy()), () => m.rules_error_privacy()],
    ["invalid_budget_options", () => alertIn(m.rules_budgets()), () => m.rules_error_budgets()],
    ["invalid_zone", () => alertIn(m.rules_zones()), () => m.rules_error_zones()],
    ["invalid_style", () => alertIn(m.rules_styles()), () => m.rules_error_styles()],
  ])("puts the API's %s on its field, and keeps what was typed", async (code, said, expected) => {
    expect.assertions(4);

    const seen = await open(json(422, { code, message: "" }));
    type(m.rules_minimum(), "61");
    save();
    await screen.findByText(expected().replaceAll("\u00A0", " "));

    expect(said()).toBe(expected());
    expect(screen.getByLabelText<HTMLInputElement>(m.rules_minimum()).value).toBe("61");
    expect(screen.queryByText(m.rules_save_failed())).toBeNull();
    expect(sent(seen)).toHaveLength(1);
  });

  it("keeps what was typed when the save fails, and takes back «saved» on a change", async () => {
    expect.assertions(4);

    await open(onceThen(empty(500), json(200, RULES)));
    type(m.rules_privacy(), "Outro texto.");
    save();

    await expect(screen.findByText(m.rules_save_failed())).resolves.toBeDefined();

    expect(screen.getByLabelText<HTMLTextAreaElement>(m.rules_privacy()).value).toBe("Outro texto.");

    save();

    await expect(screen.findByText(m.rules_saved())).resolves.toBeDefined();

    type(m.rules_reply_days(), "3");

    expect(screen.queryByText(m.rules_saved())).toBeNull();
  });

  it("no longer sends a style that was archived meanwhile", async () => {
    expect.assertions(1);

    const items = [group("estilo", [BLACK, { ...FINE, archived: true }])];
    const seen = show({
      [GROUPS]: onceThen(json(200, CATALOGUE), json(200, { items, ungrouped: [] })),
      [SAVE]: onceThen(json(422, { code: "invalid_style", message: "" }), json(200, RULES)),
    });
    await screen.findByRole("button", { name: m.rules_save() });
    save();
    await waitForElementToBeRemoved(() => screen.queryByRole("checkbox", { name: "Fineline" }));
    save();
    await screen.findByText(m.rules_saved());

    expect(sent(seen).at(-1)).toMatchObject({ excludedStyleIds: [] });
  });
});
