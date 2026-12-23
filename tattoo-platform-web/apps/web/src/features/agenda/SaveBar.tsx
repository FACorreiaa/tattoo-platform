import type { ReactElement } from "react";

import { Button } from "@/ui/Button.tsx";
import type { ButtonVariant } from "@/ui/buttonStyles.ts";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

interface SaveBarProps {
  form: { formError: string | undefined; isPending: boolean; saved: boolean };
  /** `primary` for the page's one main action. */
  variant?: ButtonVariant;
  label: string;
  /** What to say once it is saved, until something changes. */
  saved: string;
}

/** A form's submit button and what came of it. */
function SaveBar({ form, variant = "ghost", label, saved }: SaveBarProps): ReactElement {
  const { formError, isPending } = form;
  return (
    <div className="flex flex-col items-start gap-4">
      {formError === undefined ? undefined : <ErrorNote>{formError}</ErrorNote>}
      <Button type="submit" variant={variant} isPending={isPending}>
        {label}
      </Button>
      {form.saved ? <output className="text-base text-foreground">{saved}</output> : undefined}
    </div>
  );
}

export { SaveBar };
