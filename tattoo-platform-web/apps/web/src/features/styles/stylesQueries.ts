import { queryOptions } from "@tanstack/react-query";
import type { components } from "@tp/api-client";

import { failureMessage } from "@/features/clients/clientQueries.ts";
import { apiClient } from "@/lib/api.ts";
import { ApiFailureError, codeOf, retryOnlyFailures } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

type Style = components["schemas"]["Style"];

/** A style's name is 1 to 40 characters after trimming (the API's rule, checked here first). */
const NAME_MAX = 40;

/** What to say for the refusals only style and group operations get; the shared ones come from `failureMessage`. */
const STYLE_REFUSALS: Readonly<Record<string, () => string>> = {
  invalid_style_name: () => m.styles_error_name(),
  style_name_taken: () => m.styles_error_taken(),
  too_many_styles: () => m.styles_error_too_many(),
  style_not_found: () => m.styles_error_not_found(),
  invalid_style_group_name: () => m.styles_error_name(),
  style_group_name_taken: () => m.styles_error_group_taken(),
  too_many_style_groups: () => m.styles_error_too_many_groups(),
  photo_group_locked: () => m.styles_error_photo_locked(),
};

function stylesFailureMessage(error: unknown, fallback: () => string = () => m.styles_save_failed()): string {
  const code = codeOf(error);
  const say = code === undefined ? undefined : STYLE_REFUSALS[code];
  return say === undefined ? failureMessage(error, fallback) : say();
}

/** The trimmed name, or undefined when it is not 1 to 40 characters. */
function validName(text: string): string | undefined {
  const name = text.trim();
  return name.length > 0 && name.length <= NAME_MAX ? name : undefined;
}

function stylesKey(studioSlug: string): readonly ["styles", string] {
  return ["styles", studioSlug];
}

/** Every style of the studio: the active ones in position order, then the archived. Staff only. */
async function fetchStyles(): Promise<Style[]> {
  const { data, error, response } = await apiClient.GET("/styles", { params: { query: { archived: true } } });
  if (data === undefined) {
    throw new ApiFailureError("GET /styles", response, error);
  }
  return data.items;
}

// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types -- queryOptions' type carries the key's type
function stylesQuery(studioSlug: string) {
  return queryOptions({
    queryKey: [...stylesKey(studioSlug), "list"],
    queryFn: fetchStyles,
    retry: retryOnlyFailures,
  });
}

/** Adds a value last in the group `groupId`. */
async function createStyle(name: string, groupId: string): Promise<Style> {
  const { data, error, response } = await apiClient.POST("/styles", { body: { name, groupId } });
  if (data === undefined) {
    throw new ApiFailureError("POST /styles", response, error);
  }
  return data;
}

async function updateStyle(
  styleId: string,
  change: { name?: string; position?: number; groupId?: string },
): Promise<Style> {
  const { data, error, response } = await apiClient.PATCH("/styles/{styleId}", {
    params: { path: { styleId } },
    body: change,
  });
  if (data === undefined) {
    throw new ApiFailureError("PATCH /styles/{styleId}", response, error);
  }
  return data;
}

async function archiveStyle(styleId: string): Promise<Style> {
  const { data, error, response } = await apiClient.POST("/styles/{styleId}/archive", {
    params: { path: { styleId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /styles/{styleId}/archive", response, error);
  }
  return data;
}

/** Brings an archived style back at the position it had; 422 `too_many_styles` when 40 are active. */
async function restoreStyle(styleId: string): Promise<Style> {
  const { data, error, response } = await apiClient.POST("/styles/{styleId}/restore", {
    params: { path: { styleId } },
  });
  if (data === undefined) {
    throw new ApiFailureError("POST /styles/{styleId}/restore", response, error);
  }
  return data;
}

type Direction = "up" | "down";

/** What can be moved up and down a list: a value or a group. */
interface Positioned {
  id: string;
  position: number;
}

/**
 * The active items with the one at `index` moved one place, each given its place as its position.
 * Positions only order (ties break by name) and may tie or have gaps, so a plain swap of two positions
 * can move nothing: every item gets its index, and `outOfPlace` says which of them the API must be told.
 */
function moved<Item extends Positioned>(active: readonly Item[], index: number, direction: Direction): Item[] {
  const target = direction === "up" ? index - 1 : index + 1;
  const order = [...active];
  const [item] = order.splice(index, 1);
  if (item === undefined || target < 0 || target > order.length) {
    return [...active];
  }
  order.splice(target, 0, item);
  return Array.from(order.entries(), ([position, each]): Item => ({ ...each, position }));
}

/** The items of `next` whose position is not the one they have in `before`. */
function outOfPlace<Item extends Positioned>(before: readonly Item[], next: readonly Item[]): Item[] {
  const was = new Map(before.map(({ id, position }) => [id, position]));
  return next.filter(({ id, position }) => was.get(id) !== position);
}

export type { Direction, Positioned, Style };
export {
  archiveStyle,
  createStyle,
  moved,
  NAME_MAX,
  outOfPlace,
  restoreStyle,
  stylesFailureMessage,
  stylesKey,
  stylesQuery,
  updateStyle,
  validName,
};
