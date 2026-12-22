import type { ReactElement, RefObject } from "react";
import { useCallback, useId, useMemo, useRef } from "react";

import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group.tsx";
import type { Style } from "@/features/styles/stylesQueries.ts";
import { m } from "@/paraglide/messages.js";
import { Badge } from "@/ui/Badge.tsx";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { MAX_POST_TAGS } from "./portfolioQueries.ts";
import type { PostTags } from "./usePostTags.ts";

interface TagGroupProps {
  name: string;
  values: readonly Style[];
  /** Every tag on the post, of this group and the others. */
  sent: readonly string[];
  choose: (ids: string[]) => void;
}

/** One group's values as 44 px toggles under its name. With ten tags on the post the rest are disabled. */
function TagGroup({ name, values, sent, choose }: TagGroupProps): ReactElement {
  const labelId = useId();
  const full = sent.length >= MAX_POST_TAGS;
  const pressed = useMemo(() => values.map(({ id }) => id).filter((id) => sent.includes(id)), [sent, values]);
  const change = useCallback(
    (next: string[]) => {
      // This group's picks replace its own; the other groups' stay, all in the order picked.
      const kept = sent.filter((id) => !pressed.includes(id) || next.includes(id));
      const added = next.filter((id) => !sent.includes(id));
      choose([...kept, ...added].slice(0, MAX_POST_TAGS));
    },
    [choose, pressed, sent],
  );
  return (
    <div className="flex flex-col gap-2">
      <span id={labelId} className="text-sm font-medium text-muted-foreground">
        {name}
      </span>
      <ToggleGroup type="multiple" variant="outline" aria-labelledby={labelId} value={pressed} onValueChange={change}>
        {values.map((value) => (
          <ToggleGroupItem key={value.id} value={value.id} disabled={full && !pressed.includes(value.id)}>
            {value.name}
          </ToggleGroupItem>
        ))}
      </ToggleGroup>
    </div>
  );
}

interface ArchivedTagProps {
  tag: Style;
  sent: readonly string[];
  choose: (ids: string[]) => void;
  /** Where focus goes when the tag, and the button that had it, are gone. */
  focusAfter: RefObject<HTMLParagraphElement | null>;
}

/** A tag the post has that is no longer on offer: said to be archived, and removable, not pickable. */
function ArchivedTag({ tag, sent, choose, focusAfter }: ArchivedTagProps): ReactElement {
  const remove = useCallback(() => {
    focusAfter.current?.focus();
    choose(sent.filter((id) => id !== tag.id));
  }, [choose, focusAfter, sent, tag.id]);
  return (
    <li className="flex flex-wrap items-center gap-2">
      <Badge>{m.post_tags_archived({ name: tag.name })}</Badge>
      <Button onPress={remove}>{m.post_tags_remove({ name: tag.name })}</Button>
    </li>
  );
}

interface Offer {
  /** The groups with something to pick, then the ungrouped values. */
  sections: { id: string; name: string; values: Style[] }[];
  /** The post's tags that are not on offer. */
  archived: Style[];
  /** The studio has no post value at all, offered or not. */
  empty: boolean;
}

function active(values: Style[]): Style[] {
  return values.filter((value) => !value.archived);
}

/** Splits the studio's values into what can be picked and what the post keeps though it cannot. */
function offerOf({ groups = [], ungrouped }: PostTags, sent: readonly string[]): Offer {
  const sections = [
    ...groups.map(({ id, name, archived, values }) => ({ id, name, values: archived ? [] : active(values) })),
    { id: "ungrouped", name: m.styles_ungrouped(), values: active(ungrouped) },
  ].filter(({ values }) => values.length > 0);
  const offered = new Set(sections.flatMap(({ values }) => values.map(({ id }) => id)));
  const all = [...groups.flatMap(({ values }) => values), ...ungrouped];
  return {
    sections,
    archived: all.filter(({ id }) => sent.includes(id) && !offered.has(id)),
    empty: all.length === 0,
  };
}

interface TagPickerProps {
  tags: PostTags;
  error?: string | undefined;
}

/** The post's tags: the values of each group to pick from, up to ten in all. */
function TagPicker({ tags, error }: TagPickerProps): ReactElement | undefined {
  const { groups, failed, choose } = tags;
  const sent = useMemo(() => tags.toSend ?? [], [tags.toSend]);
  const hint = useRef<HTMLParagraphElement>(null);
  if (failed) {
    return <ErrorNote>{m.post_styles_failed()}</ErrorNote>;
  }
  if (groups === undefined) {
    return undefined;
  }
  const { sections, archived, empty } = offerOf(tags, sent);
  if (empty) {
    return undefined;
  }
  return (
    <div className="flex flex-col gap-4">
      {sections.map((section) => (
        <TagGroup key={section.id} name={section.name} values={section.values} sent={sent} choose={choose} />
      ))}
      {archived.length > 0 && (
        <ul className="flex flex-col gap-2">
          {archived.map((tag) => (
            <ArchivedTag key={tag.id} tag={tag} sent={sent} choose={choose} focusAfter={hint} />
          ))}
        </ul>
      )}
      <p ref={hint} tabIndex={-1} className="text-sm text-muted-foreground">
        {sent.length >= MAX_POST_TAGS ? m.post_tags_full() : m.post_tags_hint()}
      </p>
      {error !== undefined && <ErrorNote>{error}</ErrorNote>}
    </div>
  );
}

export type { TagPickerProps };
export { TagPicker };
