import type { ReactElement } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";

import type { DialogControl } from "./MenuDialog.tsx";
import { MenuDialog } from "./MenuDialog.tsx";
import type { MoveProps } from "./MoveForm.tsx";
import { MoveForm } from "./MoveForm.tsx";

/** "Mover": a value goes to another post group, last. It cannot go back to no group. */
function MoveToGroup({
  studioSlug,
  style,
  targets,
  isOpen,
  onClose,
  returnFocusRef,
}: MoveProps & DialogControl): ReactElement {
  const content = useCallback(
    (close: () => void) => <MoveForm studioSlug={studioSlug} style={style} targets={targets} close={close} />,
    [studioSlug, style, targets],
  );
  return (
    <MenuDialog
      title={m.styles_move({ name: style.name })}
      isOpen={isOpen}
      onClose={onClose}
      returnFocusRef={returnFocusRef}
    >
      {content}
    </MenuDialog>
  );
}

export { MoveToGroup };
