import { Ellipsis } from "lucide-react";
import type { ReactElement, RefObject } from "react";
import { useCallback, useRef } from "react";

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu.tsx";
import { Button } from "@/ui/Button.tsx";

/** What a menu item opens. */
type ActionKind = "rename" | "move" | "archive";

interface Action {
  kind: ActionKind;
  label: string;
}

interface ItemProps {
  action: Action;
  onPick: (kind: ActionKind) => void;
}

function Item({ action, onPick }: ItemProps): ReactElement {
  const select = useCallback(() => {
    onPick(action.kind);
  }, [action.kind, onPick]);
  return <DropdownMenuItem onSelect={select}>{action.label}</DropdownMenuItem>;
}

interface ActionsMenuProps {
  /** The button's id. */
  id: string;
  /** The button's accessible name, which names the menu too. */
  label: string;
  actions: readonly Action[];
  /** Each item opens a dialog, which lives beside this menu and gives focus back to `triggerRef`. */
  onPick: (kind: ActionKind) => void;
  triggerRef: RefObject<HTMLButtonElement | null>;
}

/** The "…" button of a value or a group, and the menu it opens. */
function ActionsMenu({ id, label, actions, onPick, triggerRef }: ActionsMenuProps): ReactElement {
  // Set when an item opens a dialog, so the closing menu does not take focus back from it.
  const picked = useRef(false);
  const pick = useCallback(
    (kind: ActionKind) => {
      picked.current = true;
      onPick(kind);
    },
    [onPick],
  );
  const closeFocus = useCallback((event: Event) => {
    if (picked.current) {
      picked.current = false;
      event.preventDefault();
    }
  }, []);
  return (
    // Not modal: a modal menu that opens a dialog can leave the page without pointer events.
    <DropdownMenu modal={false}>
      <DropdownMenuTrigger asChild>
        <Button id={id} ref={triggerRef} variant="quiet" aria-label={label} className="size-11 px-0">
          <Ellipsis aria-hidden="true" className="size-5" />
        </Button>
      </DropdownMenuTrigger>
      {/* Our `id` replaces the one Radix would name the menu by. */}
      <DropdownMenuContent align="end" aria-labelledby={id} onCloseAutoFocus={closeFocus}>
        {actions.map((action) => (
          <Item key={action.kind} action={action} onPick={pick} />
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

export type { Action, ActionKind };
export { ActionsMenu };
