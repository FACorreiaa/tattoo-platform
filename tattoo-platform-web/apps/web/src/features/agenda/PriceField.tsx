import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { Checkbox } from "@/ui/Checkbox.tsx";
import { TextField } from "@/ui/TextField.tsx";

interface PriceFieldProps {
  value: string;
  onChange: (value: string) => void;
  error: string | undefined;
  /** The price shown is a service's starting one ("desde"), as nobody changed it. */
  isStarting: boolean;
  /** What a price that is not a starting one means; most need no words. */
  description?: string | undefined;
  /** The starting price is the one agreed, as it stands. */
  isAgreed: boolean;
  onAgree: (isAgreed: boolean) => void;
}

/** A session's price. Typing another one agrees it; a starting price has a box that agrees it as it stands. */
function PriceField(props: PriceFieldProps): ReactElement {
  const { value, onChange, error, isStarting, description, isAgreed, onAgree } = props;
  return (
    <div className="flex flex-col gap-2">
      <TextField
        label={m.services_price_label()}
        description={isStarting ? m.session_price_from_hint() : description}
        inputMode="decimal"
        autoComplete="off"
        value={value}
        onChange={onChange}
        error={error}
      />
      {isStarting ? (
        <div>
          <Checkbox
            label={m.session_price_agreed()}
            description={m.session_price_agreed_hint()}
            isSelected={isAgreed}
            onChange={onAgree}
          />
        </div>
      ) : undefined}
    </div>
  );
}

export { PriceField };
