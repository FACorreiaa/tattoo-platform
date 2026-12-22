import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import type { StyleChoice } from "./useStyleChoice.ts";

/** The style step's ways on: this one, another one, or none for now. */
function StyleActions({ isPicked, confirm, another, unsure }: StyleChoice): ReactElement {
  return (
    <>
      {isPicked && (
        <>
          <Button variant="primary" onPress={confirm}>
            {m.intake_style_confirm()}
          </Button>
          <Button onPress={another}>{m.intake_style_other()}</Button>
        </>
      )}
      <Button onPress={unsure}>{m.intake_style_unsure()}</Button>
    </>
  );
}

export { StyleActions };
