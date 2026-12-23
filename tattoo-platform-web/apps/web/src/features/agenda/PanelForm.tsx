import type { ReactElement, ReactNode, RefObject, SubmitEvent } from "react";
import { useId } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import type { ButtonVariant } from "@/ui/buttonStyles.ts";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { takeFocus } from "./takeFocus.ts";

interface PanelFormProps {
  title: string;
  form: {
    formError: string | undefined;
    isPending: boolean;
    submit: (event: SubmitEvent<HTMLFormElement>) => void;
    fieldsRef: RefObject<HTMLDivElement | null>;
  };
  /** `primary` when it stands in for the page's main action. */
  variant?: ButtonVariant;
  /** Closes it, unsaved. */
  onLeave: () => void;
  children: ReactNode;
}

/** A form that opens in place on a session's page: its title takes focus, and it can be left unsaved. */
function PanelForm({ title, form, variant = "ghost", onLeave, children }: PanelFormProps): ReactElement {
  const id = useId();
  const { fieldsRef, formError, isPending, submit } = form;
  return (
    <form
      noValidate
      aria-labelledby={id}
      onSubmit={submit}
      className="flex max-w-(--container-prose) flex-col gap-6 rounded-lg border border-border p-4"
    >
      <h2 id={id} ref={takeFocus} tabIndex={-1} className="text-xl font-semibold">
        {title}
      </h2>
      <div ref={fieldsRef} className="flex flex-col gap-6">
        {children}
      </div>
      {formError === undefined ? undefined : <ErrorNote>{formError}</ErrorNote>}
      <div className="flex flex-wrap gap-3">
        <Button type="submit" variant={variant} isPending={isPending}>
          {m.agenda_artist_save()}
        </Button>
        <Button onPress={onLeave} isDisabled={isPending}>
          {m.session_cancel_back()}
        </Button>
      </div>
    </form>
  );
}

export { PanelForm };
