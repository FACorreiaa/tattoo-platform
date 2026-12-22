import { useQuery } from "@tanstack/react-query";
import { useCallback, useMemo, useState } from "react";

import { styleGroupsQuery } from "@/features/styles/groupsQueries.ts";
import type { Style } from "@/features/styles/stylesQueries.ts";

import type { Post } from "./portfolioQueries.ts";
import { tiposOf } from "./postForm.ts";

interface PhotoTipos {
  /** Each image's Tipo, by its id in the uploader; "" or absent for none. */
  chosen: Readonly<Record<string, string>>;
  choose: (imageId: string, styleId: string) => void;
  /** The photo group's values on offer; undefined while unknown, or when the studio has no photo group. */
  values: Style[] | undefined;
  /** The name of the value `styleId` when it is not on offer, to show on the photo that has it. */
  archivedName: (styleId: string) => string | undefined;
}

/**
 * The Tipo of each photo. What the post came with is kept whether or not the groups load, because the API
 * takes a Tipo left out of a save as none.
 */
function usePhotoTipos(studioSlug: string, post: Post | undefined): PhotoTipos {
  const [chosen, setChosen] = useState<Record<string, string>>(() => tiposOf(post));
  const { data } = useQuery(styleGroupsQuery(studioSlug));
  const choose = useCallback((imageId: string, styleId: string) => {
    setChosen((current) => ({ ...current, [imageId]: styleId }));
  }, []);
  return useMemo(() => {
    const groups = data?.items.filter((group) => group.target === "photo") ?? [];
    const values = groups.flatMap((group) => (group.archived ? [] : group.values.filter((value) => !value.archived)));
    const offered = new Set(values.map(({ id }) => id));
    const all = groups.flatMap((group) => group.values);
    return {
      chosen,
      choose,
      values: groups.length === 0 ? undefined : values,
      archivedName: (styleId) => (offered.has(styleId) ? undefined : all.find(({ id }) => id === styleId)?.name),
    };
  }, [choose, chosen, data]);
}

export type { PhotoTipos };
export { usePhotoTipos };
