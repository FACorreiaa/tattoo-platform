import { ChevronDownIcon } from "lucide-react";
import * as React from "react";

import { cn } from "@/lib/cn.ts";

function NativeSelect({
  className,
  size = "default",
  ...props
}: Omit<React.ComponentProps<"select">, "size"> & { size?: "sm" | "default" }) {
  return (
    <div className="group/native-select relative w-full" data-slot="native-select-wrapper">
      <select
        data-slot="native-select"
        data-size={size}
        className={cn(
          // Ours: styled as Input (DESIGN.md section 8): 44 px, `field` fill, `input` border, 16 px text,
          // the shared focus ring, a `destructive` border when invalid. Phones get their own picker.
          "min-h-11 w-full min-w-0 appearance-none rounded-md border border-input bg-field py-0 pr-10 pl-3 text-base text-foreground transition-colors duration-fast ease-out disabled:cursor-not-allowed disabled:text-subtle-foreground",
          "aria-invalid:border-destructive",
          className,
        )}
        {...props}
      />
      <ChevronDownIcon
        className="pointer-events-none absolute top-1/2 right-3 size-5 -translate-y-1/2 text-muted-foreground select-none"
        aria-hidden="true"
        data-slot="native-select-icon"
      />
    </div>
  );
}

function NativeSelectOption({ className, ...props }: React.ComponentProps<"option">) {
  return (
    <option
      data-slot="native-select-option"
      className={cn("bg-popover text-popover-foreground", className)}
      {...props}
    />
  );
}

function NativeSelectOptGroup({ className, ...props }: React.ComponentProps<"optgroup">) {
  return (
    <optgroup
      data-slot="native-select-optgroup"
      className={cn("bg-popover text-popover-foreground", className)}
      {...props}
    />
  );
}

export { NativeSelect, NativeSelectOptGroup, NativeSelectOption };
