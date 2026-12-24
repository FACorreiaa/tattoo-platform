import type { ReactElement } from "react";

import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet.tsx";
import { m } from "@/paraglide/messages.js";

import { ConsoleNav } from "./ConsoleNav.tsx";
import type { NavGroup } from "./navItems.ts";

interface MoreSheetProps {
  studioSlug: string;
  groups: readonly NavGroup[];
  isOpen: boolean;
  onOpenChange: (isOpen: boolean) => void;
  /** Called once it has closed, to put the focus back on what opened it. */
  onClosed: (event: Event) => void;
  onChoose: () => void;
}

/** What "Mais" opens: the groups the tab bar has no room for. A chunk of its own, outside the console's first load. */
function MoreSheet({ studioSlug, groups, isOpen, onOpenChange, onClosed, onChoose }: MoreSheetProps): ReactElement {
  return (
    <Sheet open={isOpen} onOpenChange={onOpenChange}>
      {/* The title names the sheet; its links say the rest, so there is no separate description. */}
      <SheetContent
        side="bottom"
        aria-describedby={undefined}
        closeLabel={m.shell_menu_close()}
        onCloseAutoFocus={onClosed}
        className="px-4 pt-4 pb-(--foot-gap)"
      >
        <SheetTitle className="px-3">{m.nav_more()}</SheetTitle>
        <nav aria-label={m.nav_more()}>
          <ConsoleNav studioSlug={studioSlug} groups={groups} onChoose={onChoose} />
        </nav>
      </SheetContent>
    </Sheet>
  );
}

export { MoreSheet };
