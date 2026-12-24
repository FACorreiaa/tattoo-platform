import type { ReactElement } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import { takeFocus } from "./takeFocus.ts";
import type { SessionDesk } from "./useSessionDesk.ts";

/** Opens the form for another time; left unsaved, it gives focus back here. */
function MoveButton({ desk: { open, left } }: { desk: SessionDesk }): ReactElement {
  const move = useCallback(() => {
    open("move");
  }, [open]);
  return (
    <Button ref={left === "move" ? takeFocus : undefined} onPress={move}>
      {m.session_move()}
    </Button>
  );
}

export { MoveButton };
