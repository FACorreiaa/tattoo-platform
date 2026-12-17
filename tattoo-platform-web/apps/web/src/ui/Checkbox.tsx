import type { ReactElement } from "react";
import { useCallback } from "react";

import { Checkbox as ShadcnCheckbox } from "@/components/ui/checkbox.tsx";
import { Label } from "@/components/ui/label.tsx";
import { cn } from "@/lib/cn.ts";

interface CheckboxProps {
  /** The visible label, next to the box; it is also the control's name. */
  label: string;
  isSelected: boolean;
  onChange: (isSelected: boolean) => void;
  name?: string | undefined;
  className?: string | undefined;
}

/**
 * The shadcn checkbox in a label, so the whole row (box and words) is the 44 px target. The box is
 * `radius-sm` with an `input` border on `muted`; checked, it shows a tick in `foreground`. The ink stays
 * for the page's primary action. The shared focus ring is drawn on the box.
 */
function Checkbox({ label, isSelected, onChange, name, className }: CheckboxProps): ReactElement {
  const change = useCallback(
    (checked: boolean | "indeterminate") => {
      onChange(checked === true);
    },
    [onChange],
  );
  return (
    <Label className={cn("min-h-11 cursor-pointer gap-3 text-base font-normal text-foreground", className)}>
      <ShadcnCheckbox checked={isSelected} onCheckedChange={change} name={name} />
      <span>{label}</span>
    </Label>
  );
}

export type { CheckboxProps };
export { Checkbox };
