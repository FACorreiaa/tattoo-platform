import type { ReactElement, RefObject } from "react";
import { useCallback, useId, useMemo, useRef } from "react";

import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group.tsx";
import type { Style } from "@/features/styles/stylesQueries.ts";
import { cn } from "@/lib/cn.ts";
import { m } from "@/paraglide/messages.js";
import { Badge } from "@/ui/Badge.tsx";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { MAX_POST_TAGS } from "./portfolioQueries.ts";
import type { PostTags } from "./usePostTags.ts";

/** Names can be 40 characters long: on a phone they wrap inside their control. */
const WRAPS = "max-w-full shrink whitespace-normal wrap-anywhere";

interface ArchivedTagProps {
  tag: Style;
  chosen: readonly string[];
  choose: (ids: string[]) => void;
  /** Where focus goes when the tag, and the button that had it, are gone. */
  focusAfter: RefObject<HTMLParagraphElement | null>;
}

/** A tag the post has that is no longer on offer: said to be archived, and removable, not pickable. */
function ArchivedTag({ tag, chosen, choose, focusAfter }: ArchivedTagProps): ReactElement {
  const remove = useCallback(() => {
    focusAfter.current?.focus();
    choose(chosen.filter((id) => id !== tag.id));
  }, [choose, chosen, focusAfter, tag.id]);
  return (
    <li className="flex flex-wrap items-center gap-2">
      <Badge className={WRAPS}>{m.post_tags_archived({ name: tag.name })}</Badge>
      <Button className={cn(WRAPS, "py-2")} onPress={remove}>
        {m.post_tags_remove({ name: tag.name })}
      </Button>
    </li>
  );
}

interface Section {
  id: string;
  name: string;
  /** The values on offer. */
  values: Style[];
  /** The post's tags of this group that are not. */
  archived: Style[];
}

interface TagGroupProps {
  section: Section;
  chosen: readonly string[];
  choose: (ids: string[]) => void;
  /** Ten tags are on the post: the rest cannot be picked. */
  full: boolean;
  /** The line under the picker, which says so. */
  hint: RefObject<HTMLParagraphElement | null>;
  hintId: string;
}

/** One group: its name, its values as 44 px toggles, then the post's archived tags of it. */
function TagGroup({ section, chosen, choose, full, hint, hintId }: TagGroupProps): ReactElement {
  const { name, values, archived } = section;
  const labelId = useId();
  const pressed = useMemo(() => values.map(({ id }) => id).filter((id) => chosen.includes(id)), [chosen, values]);
  const change = useCallback(
    (next: string[]) => {
      // This group's picks replace its own; every other tag stays, all in the order picked.
      const kept = chosen.filter((id) => !pressed.includes(id) || next.includes(id));
      choose([...kept, ...next.filter((id) => !chosen.includes(id))]);
    },
    [choose, chosen, pressed],
  );
  return (
    <div className="flex flex-col gap-2">
      <span id={labelId} className="text-sm font-medium text-muted-foreground">
        {name}
      </span>
      {values.length > 0 && (
        <ToggleGroup
          type="multiple"
          variant="outline"
          className="max-w-full"
          aria-labelledby={labelId}
          aria-describedby={hintId}
          value={pressed}
          onValueChange={change}
        >
          {values.map((value) => (
            <ToggleGroupItem
              key={value.id}
              value={value.id}
              className={cn(WRAPS, "py-2")}
              disabled={full && !pressed.includes(value.id)}
            >
              {value.name}
            </ToggleGroupItem>
          ))}
        </ToggleGroup>
      )}
      {archived.length > 0 && (
        <ul aria-labelledby={labelId} className="flex flex-col gap-2">
          {archived.map((tag) => (
            <ArchivedTag key={tag.id} tag={tag} chosen={chosen} choose={choose} focusAfter={hint} />
          ))}
        </ul>
      )}
    </div>
  );
}

interface Offer {
  /** The groups with something to pick or a tag of the post's to show, then the ungrouped values. */
  sections: Section[];
  /** The studio has no post value at all, offered or not. */
  empty: boolean;
}

/** Splits each group's values into what can be picked and what the post keeps though it cannot. */
function offerOf({ groups = [], ungrouped }: PostTags, sent: readonly string[]): Offer {
  const all = [...groups, { id: "ungrouped", name: m.styles_ungrouped(), archived: false, values: ungrouped }];
  const sections = all.map(({ id, name, archived, values }) => {
    const offered = archived ? [] : values.filter((value) => !value.archived);
    const kept = values.filter((value) => sent.includes(value.id) && !offered.includes(value));
    return { id, name, values: offered, archived: kept };
  });
  return {
    sections: sections.filter((section) => section.values.length > 0 || section.archived.length > 0),
    empty: all.every((group) => group.values.length === 0),
  };
}

interface TagPickerProps {
  tags: PostTags;
  error?: string | undefined;
}

/** The post's tags: the values of each group to pick from, up to ten in all. */
function TagPicker({ tags, error }: TagPickerProps): ReactElement | undefined {
  const { groups, failed, chosen, choose } = tags;
  const sent = useMemo(() => tags.toSend ?? [], [tags.toSend]);
  const hint = useRef<HTMLParagraphElement>(null);
  const hintId = useId();
  if (failed) {
    return <ErrorNote>{m.post_styles_failed()}</ErrorNote>;
  }
  if (groups === undefined) {
    return undefined;
  }
  const { sections, empty } = offerOf(tags, sent);
  if (empty) {
    return undefined;
  }
  const full = sent.length >= MAX_POST_TAGS;
  return (
    <div className="flex flex-col gap-4">
      {sections.map((section) => (
        <TagGroup
          key={section.id}
          section={section}
          chosen={chosen}
          choose={choose}
          full={full}
          hint={hint}
          hintId={hintId}
        />
      ))}
      <p id={hintId} ref={hint} tabIndex={-1} className="text-sm text-muted-foreground">
        {full ? m.post_tags_full() : m.post_tags_hint()}
      </p>
      {error !== undefined && <ErrorNote>{error}</ErrorNote>}
    </div>
  );
}

export type { TagPickerProps };
export { TagPicker };
