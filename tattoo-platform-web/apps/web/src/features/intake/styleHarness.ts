import { fireEvent, screen } from "@testing-library/react";

import { post } from "@/features/studio/galleryFixtures.ts";
import type { Handler, Routes, SeenRequest } from "@/testing/stubApi.ts";

import type { PublicIntake } from "./decline.ts";
import { INTAKE, rules, settle, visit } from "./intakeHarness.ts";

// The style step of the whole page, at a studio that offers styles and has work in them.

const POSTS = "GET /public/studios/demo/posts";
const STYLES: PublicIntake["styles"] = [
  { id: "fineline", name: "Fineline" },
  { id: "blackwork", name: "Blackwork" },
];
const GROUPED: PublicIntake["styles"] = [
  { id: "fineline", name: "Fineline", groupName: "Estilo" },
  { id: "blackwork", name: "Blackwork", groupName: "Estilo" },
  { id: "animals", name: "Animais", groupName: "Assunto" },
  { id: "loose", name: "Sem grupo" },
];

/** Posts of the style asked for, two of them unless `ids` says otherwise. */
function work(...ids: string[]): Handler {
  return (request) => {
    const tag = new URL(request.url).searchParams.get("tag") ?? "";
    const items = ids.map((id) => post(`${tag}-${id}`));
    return Response.json({ items, applied: [{ id: tag, name: tag }], sort: "recent" });
  };
}

function offering(styles: PublicIntake["styles"], routes: Routes = {}): Routes {
  return { [INTAKE]: rules({ styles }), [POSTS]: work("a", "b"), ...routes };
}

async function open(routes: Routes = offering(STYLES), hash = ""): Promise<SeenRequest[]> {
  const seen = visit(routes, hash);
  await settle();
  return seen;
}

async function pick(name: string): Promise<void> {
  fireEvent.click(screen.getByRole("radio", { name }));
  await settle();
}

function button(name: string): HTMLElement | null {
  return screen.queryByRole("button", { name });
}

function works(): (string | null)[] {
  return screen
    .queryAllByRole("link")
    .map((link) => link.getAttribute("href"))
    .filter((href) => href?.includes("/p/") === true);
}

export { button, GROUPED, offering, open, pick, POSTS, STYLES, work, works };
