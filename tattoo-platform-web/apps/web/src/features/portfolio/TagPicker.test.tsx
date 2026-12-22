import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { CATALOGUE, FINE, LOOSE, ROMAN, STYLE_GROUP, SUBJECT_GROUP, TRIBAL } from "@/features/styles/stylesFixtures.ts";
import { m } from "@/paraglide/messages.js";
import { renderAsMember } from "@/testing/session.tsx";
import { json, stubApi } from "@/testing/stubApi.ts";

import type { Post } from "./portfolioQueries.ts";
import { TagPicker } from "./TagPicker.tsx";
import { usePostTags } from "./usePostTags.ts";

/** Twelve values in "Estilo", to reach the limit of ten. */
const MANY = Array.from({ length: 12 }, (_value, index) => ({
  ...FINE,
  id: `60000000-0000-4000-8000-0000000001${String(index).padStart(2, "0")}`,
  name: `Valor ${index + 1}`,
  position: index,
}));

function show(catalogue: unknown, styleIds: string[] = []): void {
  stubApi({ "GET /style-groups": json(200, catalogue) });
  const post: Post = { id: "p", state: "draft", caption: "", artistUserId: "u", styleIds, media: [] };
  function Harness(): ReactElement {
    const tags = usePostTags("demo", post);
    return (
      <>
        <TagPicker tags={tags} />
        <output data-testid="to-send">{JSON.stringify(tags.toSend)}</output>
      </>
    );
  }
  renderAsMember("owner", Harness, "/app/portfolio/new");
}

function toSend(): unknown {
  return JSON.parse(screen.getByTestId("to-send").textContent ?? "null");
}

function button(name: string): HTMLElement {
  return screen.getByRole("button", { name });
}

describe("tagPicker", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("shows one labelled group per post group, and Sem grupo, but never the Tipo group", async () => {
    expect.hasAssertions();

    show({ ...CATALOGUE, ungrouped: [LOOSE] });
    const style = await screen.findByRole("toolbar", { name: STYLE_GROUP.name });

    expect(within(style).getByRole("button", { name: FINE.name })).toBeDefined();
    expect(within(style).queryByRole("button", { name: TRIBAL.name })).toBeNull();

    const subject = screen.getByRole("toolbar", { name: SUBJECT_GROUP.name });
    const loose = screen.getByRole("toolbar", { name: m.styles_ungrouped() });

    expect(within(subject).getByRole("button", { name: ROMAN.name })).toBeDefined();
    expect(within(loose).getByRole("button", { name: LOOSE.name })).toBeDefined();
    expect(screen.queryByRole("toolbar", { name: "Tipo" })).toBeNull();
  });

  it("adds across groups in the order picked, and keeps the other groups' picks", async () => {
    expect.hasAssertions();

    show(CATALOGUE);
    fireEvent.click(await screen.findByRole("button", { name: ROMAN.name }));
    fireEvent.click(button(FINE.name));

    expect(toSend()).toStrictEqual([ROMAN.id, FINE.id]);

    fireEvent.click(button(ROMAN.name));

    expect(toSend()).toStrictEqual([FINE.id]);
  });

  it("disables the eleventh toggle and says why, counting every group", async () => {
    expect.hasAssertions();

    show(
      { ...CATALOGUE, items: [{ ...STYLE_GROUP, values: MANY }, SUBJECT_GROUP] },
      MANY.slice(0, 9).map(({ id }) => id),
    );
    await screen.findByRole("button", { name: "Valor 1" });

    expect(screen.queryByText(m.post_tags_full())).toBeNull();
    expect(screen.getByText(m.post_tags_hint())).toBeDefined();

    fireEvent.click(button(ROMAN.name));

    expect(button("Valor 11").hasAttribute("disabled")).toBe(true);
    expect(button("Valor 1").hasAttribute("disabled")).toBe(false);
    expect(screen.getByText(m.post_tags_full())).toBeDefined();
  });

  it("frees the other toggles when one of the ten is unpicked", async () => {
    expect.hasAssertions();

    show(
      { ...CATALOGUE, items: [{ ...STYLE_GROUP, values: MANY }] },
      MANY.slice(0, 10).map(({ id }) => id),
    );
    fireEvent.click(await screen.findByRole("button", { name: "Valor 1" }));

    expect(button("Valor 11").hasAttribute("disabled")).toBe(false);
  });

  it("shows an archived tag as a badge, still to be sent", async () => {
    expect.hasAssertions();

    show(CATALOGUE, [TRIBAL.id, FINE.id]);

    await expect(screen.findByText(m.post_tags_archived({ name: TRIBAL.name }))).resolves.toBeDefined();
    expect(toSend()).toStrictEqual([TRIBAL.id, FINE.id]);
  });

  it("removes an archived tag with Tirar, keeping focus off the page body", async () => {
    expect.hasAssertions();

    show(CATALOGUE, [TRIBAL.id, FINE.id]);
    const remove = await screen.findByRole("button", { name: m.post_tags_remove({ name: TRIBAL.name }) });
    remove.focus();
    fireEvent.click(remove);

    expect(toSend()).toStrictEqual([FINE.id]);
    expect(screen.queryByText(m.post_tags_archived({ name: TRIBAL.name }))).toBeNull();
    expect(document.activeElement?.textContent).toBe(m.post_tags_hint());
  });

  it("treats the values of an archived group as archived", async () => {
    expect.hasAssertions();

    show({ ...CATALOGUE, items: [STYLE_GROUP, { ...SUBJECT_GROUP, archived: true }] }, [ROMAN.id]);

    await expect(screen.findByText(m.post_tags_archived({ name: ROMAN.name }))).resolves.toBeDefined();
    expect(screen.queryByRole("toolbar", { name: SUBJECT_GROUP.name })).toBeNull();
    expect(screen.queryByRole("button", { name: ROMAN.name })).toBeNull();
  });
});
