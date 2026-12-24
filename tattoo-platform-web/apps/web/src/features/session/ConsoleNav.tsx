import type { ReactElement } from "react";
import { useId } from "react";

import type { NavGroup } from "./navItems.ts";
import { NavLink } from "./NavLink.tsx";

interface GroupProps {
  group: NavGroup;
  studioSlug: string;
  onChoose?: (() => void) | undefined;
}

function Group({ group, studioSlug, onChoose }: GroupProps): ReactElement {
  const labelId = useId();
  return (
    <div className="flex flex-col gap-1">
      {group.label === undefined ? undefined : (
        <p id={labelId} className="px-3 text-sm text-muted-foreground">
          {group.label()}
        </p>
      )}
      <ul aria-labelledby={group.label === undefined ? undefined : labelId} className="flex flex-col">
        {group.items.map((item) => (
          <li key={item.to}>
            <NavLink item={item} shape="row" studioSlug={studioSlug} onClick={onChoose} />
          </li>
        ))}
      </ul>
    </div>
  );
}

interface ConsoleNavProps {
  /** The active studio, whose new requests the badge counts. */
  studioSlug: string;
  /** What the person may open (`navGroups`). */
  groups: readonly NavGroup[];
  /** Called when a screen is chosen: the sheet closes itself with it. */
  onChoose?: (() => void) | undefined;
}

/** The console's screens as rows, group by group: the sidebar, and what "Mais" opens on a phone. */
function ConsoleNav({ studioSlug, groups, onChoose }: ConsoleNavProps): ReactElement {
  return (
    <div className="flex flex-col gap-6">
      {groups.map((group) => (
        <Group key={group.id} group={group} studioSlug={studioSlug} onChoose={onChoose} />
      ))}
    </div>
  );
}

export type { ConsoleNavProps };
export { ConsoleNav };
