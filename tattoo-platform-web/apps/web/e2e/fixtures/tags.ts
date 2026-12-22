import type { APIRequestContext } from "@playwright/test";
import { expect } from "@playwright/test";

import type { Studio } from "./images.ts";

// The studio's tags through the API, for the post editor's spec.

interface Value {
  id: string;
  name: string;
  archived: boolean;
}

interface Group {
  id: string;
  name: string;
  values: Value[];
}

/** The studio's groups with their values, archived ones included, as the editor reads them. */
async function styleGroups(request: APIRequestContext): Promise<Group[]> {
  const response = await request.get("/api/style-groups?archived=true");
  expect(response.ok(), "GET /style-groups").toBe(true);
  // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- the API's own documented answer
  const body = (await response.json()) as { items: Group[] };
  return body.items;
}

/**
 * The id of an active value `name` in the group `groupName`: restored from an earlier run, or made now. The
 * seed never removes a value, so a spec reuses its own by name.
 */
async function ownValue({ request, headers }: Studio, groupName: string, name: string): Promise<string> {
  const groups = await styleGroups(request);
  const group = groups.find((each) => each.name === groupName);
  const old = group?.values.find((value) => value.name === name);
  if (old?.archived === false) {
    return old.id;
  }
  const response =
    old === undefined
      ? await request.post("/api/styles", { headers, data: { name, groupId: group?.id } })
      : await request.post(`/api/styles/${old.id}/restore`, { headers });
  expect(response.ok(), "the spec's own value").toBe(true);
  // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- the API's own documented answer
  const made = (await response.json()) as Value;
  return made.id;
}

export { ownValue, styleGroups };
