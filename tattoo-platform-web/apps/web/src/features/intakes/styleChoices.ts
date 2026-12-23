import type { StyleGroupList } from "@/features/styles/groupsQueries.ts";

interface StyleChoice {
  id: string;
  name: string;
}

/** The styles of one tag group, or (`name` undefined) those of none. */
interface StyleChoices {
  id: string;
  name: string | undefined;
  values: readonly StyleChoice[];
}

/** What the public form can offer: the active values of the active post groups, then the active ungrouped ones. */
function choicesOf({ items, ungrouped }: StyleGroupList): readonly StyleChoices[] {
  const groups = items.filter(({ target, archived }) => target === "post" && !archived);
  return [
    ...groups.map(({ id, name, values }) => ({ id, name, values: values.filter(({ archived }) => !archived) })),
    { id: "ungrouped", name: undefined, values: ungrouped.filter(({ archived }) => !archived) },
  ].filter(({ values }) => values.length > 0);
}

/**
 * `ids` without the values the catalogue shows as no longer offered, which the API would refuse. An id it does not
 * have at all stays: a style someone has just added is for the API to judge.
 */
function stillOffered(ids: readonly string[], catalogue: StyleGroupList): readonly string[] {
  const offered = new Set(choicesOf(catalogue).flatMap(({ values }) => values.map(({ id }) => id)));
  const known = new Set(
    [...catalogue.items.flatMap(({ values }) => values), ...catalogue.ungrouped].map(({ id }) => id),
  );
  return ids.filter((id) => offered.has(id) || !known.has(id));
}

export type { StyleChoices };
export { choicesOf, stillOffered };
