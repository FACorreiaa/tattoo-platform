import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import type { StyleChoice } from "./useStyleChoice.ts";

interface StyleActionsProps extends StyleChoice {
  /** A request is on its way: each of these would change what is in it. */
  isDisabled: boolean;
}

/** The style step's ways on: this one, another one, or none for now. */
function StyleActions({ isPicked, isDisabled, confirm, another, unsure }: StyleActionsProps): ReactElement {
  return (
    <>
      {isPicked && (
        <>
          <Button variant="primary" isDisabled={isDisabled} onPress={confirm}>
            {m.intake_style_confirm()}
          </Button>
          <Button isDisabled={isDisabled} onPress={another}>
            {m.intake_style_other()}
          </Button>
        </>
      )}
      <Button isDisabled={isDisabled} onPress={unsure}>
        {m.intake_style_unsure()}
      </Button>
    </>
  );
}

export { StyleActions };
