import { useMutation } from "@tanstack/react-query";
import type { ReactElement, SubmitEvent } from "react";
import { useCallback, useState } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { TextField } from "@/ui/TextField.tsx";

import { stylesFailureMessage, validName } from "./stylesQueries.ts";
import { useRefreshStyles } from "./useStyleWrites.ts";

/** What the field says: a name that cannot be sent, or the API's refusal of the one that was. */
function fieldError(invalid: boolean, failure: Error | null): string | undefined {
  if (invalid) {
    return m.styles_error_name();
  }
  return failure === null || isStudioSwitch(failure) ? undefined : stylesFailureMessage(failure);
}

interface NameFormProps {
  studioSlug: string;
  /** The field's label. */
  label: string;
  /** The button's label. */
  action: string;
  create: (name: string) => Promise<unknown>;
}

/** A name and a button that adds it, a value or a group. The field empties once it is in. */
function NameForm({ studioSlug, label, action, create }: NameFormProps): ReactElement {
  const [name, setName] = useState("");
  const [invalid, setInvalid] = useState(false);
  const refresh = useRefreshStyles(studioSlug);
  const add = useMutation({
    mutationFn: create,
    onSuccess: async () => {
      setName("");
      await refresh();
    },
  });
  const { mutate, reset } = add;
  const change = useCallback(
    (value: string) => {
      setName(value);
      setInvalid(false);
      reset();
    },
    [reset],
  );
  const submit = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      const valid = validName(name);
      setInvalid(valid === undefined);
      if (valid !== undefined) {
        mutate(valid);
      }
    },
    [mutate, name],
  );
  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-3 sm:flex-row sm:items-start">
      <TextField
        label={label}
        description={m.styles_name_hint()}
        value={name}
        onChange={change}
        error={fieldError(invalid, add.error)}
        className="min-w-0 flex-1"
      />
      {/* Level with the input, under the label: the label is one `text-sm` line and a `gap-2`. */}
      <Button type="submit" isPending={add.isPending} className="sm:mt-7">
        {action}
      </Button>
    </form>
  );
}

export type { NameFormProps };
export { NameForm };
