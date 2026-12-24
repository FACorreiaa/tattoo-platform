import { m } from "@/paraglide/messages.js";

import type { LinkKind } from "./profileQueries.ts";

/** A link as the form holds it: `key` keeps React's rows stable when one is removed. */
interface LinkRow {
  key: number;
  kind: LinkKind;
  value: string;
}

const KIND_LABELS: Readonly<Record<LinkKind, () => string>> = {
  instagram: () => m.profile_link_kind_instagram(),
  tiktok: () => m.profile_link_kind_tiktok(),
  website: () => m.profile_link_kind_website(),
  email: () => m.profile_link_kind_email(),
};

/** What to type, where the kind alone does not say it. */
const KIND_HINTS: Readonly<Partial<Record<LinkKind, () => string>>> = {
  instagram: () => m.profile_link_hint_handle(),
  tiktok: () => m.profile_link_hint_handle(),
  website: () => m.profile_link_hint_website(),
};

/** What to say when the API refuses a link (`invalid_link`), by its kind. */
const KIND_ERRORS: Readonly<Record<LinkKind, () => string>> = {
  instagram: () => m.profile_error_link_handle(),
  tiktok: () => m.profile_error_link_handle(),
  website: () => m.profile_error_link_website(),
  email: () => m.profile_error_link_email(),
};

let rowKeys = 0;

function rowOf(kind: LinkKind, value: string): LinkRow {
  rowKeys += 1;
  return { key: rowKeys, kind, value };
}

export type { LinkRow };
export { KIND_ERRORS, KIND_HINTS, KIND_LABELS, rowOf };
