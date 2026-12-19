import type { ChangeEvent, ReactElement } from "react";
import { useCallback } from "react";

import { cn } from "@/lib/cn.ts";

import type { ButtonVariant } from "./buttonStyles.ts";
import { buttonStyles } from "./buttonStyles.ts";

interface FileButtonProps {
  /** The button's words, which also name the file input. */
  label: string;
  /** The MIME types offered in the picker, as the `accept` attribute takes them. */
  accept: string;
  multiple?: boolean | undefined;
  onFiles: (files: File[]) => void;
  variant?: ButtonVariant | undefined;
  isDisabled?: boolean | undefined;
  /** Help text read after the label, such as the accepted types and size. */
  describedBy?: string | undefined;
  className?: string | undefined;
}

/**
 * A native `input type="file"` that looks like our Button: the input is visually hidden inside its label,
 * so the words come from Paraglide (never the browser's "No file chosen"), a tap anywhere on it opens the
 * picker, and the keyboard reaches the input itself. The label draws the shared focus ring while the
 * input has keyboard focus. The input is emptied after each pick, so the same file can be picked again.
 */
function FileButton({
  label,
  accept,
  multiple = false,
  onFiles,
  variant = "ghost",
  isDisabled = false,
  describedBy,
  className,
}: FileButtonProps): ReactElement {
  const change = useCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      const files = [...(event.target.files ?? [])];
      event.target.value = "";
      if (files.length > 0) {
        onFiles(files);
      }
    },
    [onFiles],
  );
  return (
    <label
      data-disabled={isDisabled || undefined}
      className={cn(
        buttonStyles(variant),
        "cursor-pointer has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-ring",
        "data-disabled:cursor-not-allowed data-disabled:border-transparent data-disabled:bg-muted data-disabled:text-subtle-foreground",
        className,
      )}
    >
      <input
        type="file"
        className="sr-only"
        accept={accept}
        multiple={multiple}
        disabled={isDisabled}
        aria-describedby={describedBy}
        onChange={change}
      />
      {label}
    </label>
  );
}

export type { FileButtonProps };
export { FileButton };
