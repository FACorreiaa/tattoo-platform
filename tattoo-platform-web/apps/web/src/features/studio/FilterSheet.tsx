import { QueryClient, useQuery } from "@tanstack/react-query";
import type { ReactElement, RefObject } from "react";
import { useCallback, useId, useMemo, useState } from "react";

import { Sheet, SheetContent, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet.tsx";
import { Skeleton } from "@/components/ui/skeleton.tsx";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group.tsx";
import { beacon } from "@/features/visitor/beacon.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { PublicStyle, PublicTagGroup } from "./loadStudio.ts";
import { loadTags } from "./loadStudio.ts";

/** Names can be 40 characters long: on a phone they wrap inside their control. */
const WRAPS = "max-w-full shrink whitespace-normal wrap-anywhere py-2";

interface FacetProps {
  group: PublicTagGroup;
  chosen: readonly string[];
  choose: (ids: string[]) => void;
}

/** One group: its name and its values as 44 px toggles, any number of them on. */
function Facet({ group, chosen, choose }: FacetProps): ReactElement {
  const { name, values } = group;
  const labelId = useId();
  const pressed = useMemo(() => values.map(({ id }) => id).filter((id) => chosen.includes(id)), [chosen, values]);
  const change = useCallback(
    (next: string[]) => {
      // This group's picks replace its own; every other tag stays.
      const kept = chosen.filter((id) => !pressed.includes(id) || next.includes(id));
      choose([...kept, ...next.filter((id) => !chosen.includes(id))]);
    },
    [choose, chosen, pressed],
  );
  return (
    <div className="flex flex-col gap-2">
      <span id={labelId} className="text-sm font-medium wrap-anywhere text-muted-foreground">
        {name ?? m.studio_gallery_other_group()}
      </span>
      <ToggleGroup
        type="multiple"
        variant="outline"
        className="max-w-full"
        aria-labelledby={labelId}
        value={pressed}
        onValueChange={change}
      >
        {values.map((value) => (
          <ToggleGroupItem key={value.id} value={value.id} className={WRAPS}>
            {value.name}
          </ToggleGroupItem>
        ))}
      </ToggleGroup>
    </div>
  );
}

/** A group's name and its toggles, while the groups are on their way. */
function FacetSkeleton(): ReactElement {
  return (
    <div className="flex flex-col gap-2">
      <span className="sr-only">{m.common_loading()}</span>
      <Skeleton className="h-5 w-24" />
      <Skeleton className="h-11 w-48" />
    </div>
  );
}

interface FormProps {
  slug: string;
  client: QueryClient;
  tags: readonly string[];
  applied: readonly PublicStyle[];
  onApply: (ids: string[]) => void;
}

/** The groups on offer and "Ver trabalhos". Mounted with each opening, so it starts from the URL's tags. */
function FilterForm({ slug, client, tags: current, applied, onApply }: FormProps): ReactElement {
  const [chosen, setChosen] = useState(() => [...current]);
  const tags = useQuery({ queryKey: ["public-tags", slug], queryFn: () => loadTags(slug) }, client);
  const apply = useCallback(() => {
    // The URL can carry ids the API ignores, and only 20 count: keep what is on offer or applied. With
    // nothing on offer yet, nothing can have been picked, and a tag still loading must not be lost.
    const offered = tags.data?.flatMap(({ values }) => values);
    const known = offered === undefined ? undefined : new Set([...offered, ...applied].map(({ id }) => id));
    const next = known === undefined ? chosen : chosen.filter((id) => known.has(id));
    // Filtering by a style or a subject is a view of it, once it is applied: a tap that is taken back or
    // closed away is not, nor is a tag that was on already. A Tipo is not counted.
    for (const { target, values } of tags.data ?? []) {
      for (const { id: styleId } of target === "post" ? values : []) {
        if (next.includes(styleId) && !current.includes(styleId)) {
          beacon(slug, { kind: "style_view", styleId });
        }
      }
    }
    onApply(next);
  }, [applied, chosen, current, onApply, slug, tags.data]);
  return (
    <>
      <div className="flex min-h-0 flex-col gap-6 overflow-y-auto px-4 py-1">
        {tags.isPending && <FacetSkeleton />}
        {tags.isError && <ErrorNote>{m.studio_gallery_tags_failed()}</ErrorNote>}
        {tags.data?.map((group) => (
          <Facet key={group.id ?? "other"} group={group} chosen={chosen} choose={setChosen} />
        ))}
      </div>
      <SheetFooter>
        <Button variant="primary" onPress={apply}>
          {m.studio_gallery_filter_apply()}
        </Button>
      </SheetFooter>
    </>
  );
}

interface FilterSheetProps {
  slug: string;
  open: boolean;
  /** The newest URL's tags, one still loading included. */
  tags: readonly string[];
  /** The tags the posts shown are filtered by. */
  applied: readonly PublicStyle[];
  onOpenChange: (open: boolean) => void;
  onApply: (ids: string[]) => void;
  /** The button that opened the sheet: focus goes back to it on closing. */
  returnFocus: RefObject<HTMLButtonElement | null>;
}

/** "Filtrar trabalhos": the studio's tags in a bottom sheet. Its own chunk, fetched on the first opening. */
function FilterSheet({
  slug,
  open,
  tags,
  applied,
  onOpenChange,
  onApply,
  returnFocus,
}: FilterSheetProps): ReactElement {
  // Its own client: public pages have none, and only this sheet needs one.
  const client = useMemo(() => new QueryClient({ defaultOptions: { queries: { retry: false } } }), []);
  const focusBack = useCallback(
    (event: Event) => {
      // The sheet has no Radix trigger to return to.
      event.preventDefault();
      returnFocus.current?.focus();
    },
    [returnFocus],
  );
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        side="bottom"
        closeLabel={m.studio_gallery_filter_close()}
        aria-describedby={undefined}
        className="mx-auto max-w-page overflow-hidden"
        onCloseAutoFocus={focusBack}
      >
        <SheetHeader className="pr-16">
          <SheetTitle>{m.studio_gallery_filter_title()}</SheetTitle>
        </SheetHeader>
        <FilterForm slug={slug} client={client} tags={tags} applied={applied} onApply={onApply} />
      </SheetContent>
    </Sheet>
  );
}

export type { FilterSheetProps };
export { FilterSheet };
