import type { ChangeEvent, ReactElement } from "react";
import { useCallback } from "react";

import { Input } from "@/components/ui/input.tsx";
import { Label } from "@/components/ui/label.tsx";
import { m } from "@/paraglide/messages.js";
import { useFieldMessageIds } from "@/ui/fieldMessage.ts";
import { FieldMessage } from "@/ui/FieldMessage.tsx";

/** The sign every Instagram handle starts with: the same in every language, so not a message. */
const AT = "@";

/**
 * The Instagram handle, with the `@` shown in the field so nobody wonders whether to type it (the API
 * ignores one typed anyway). Below it, always, who sees the vote.
 */
function HandleField({
  value,
  onChange,
  error,
}: {
  value: string;
  onChange: (value: string) => void;
  error: string | undefined;
}): ReactElement {
  const description = m.public_poll_handle_hint();
  const ids = useFieldMessageIds(error, description);
  const change = useCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onChange(event.target.value);
    },
    [onChange],
  );
  return (
    <div className="flex flex-col gap-2">
      <Label htmlFor={ids.control}>{m.public_poll_handle_label()}</Label>
      <div className="relative">
        <span
          aria-hidden="true"
          className="pointer-events-none absolute inset-y-0 left-3 flex items-center text-base text-subtle-foreground"
        >
          {AT}
        </span>
        <Input
          id={ids.control}
          name="handle"
          className="pl-8"
          autoCapitalize="none"
          autoComplete="off"
          autoCorrect="off"
          spellCheck={false}
          value={value}
          onChange={change}
          aria-invalid={error === undefined ? undefined : true}
          aria-describedby={ids.describedBy}
        />
      </div>
      <FieldMessage ids={ids} error={error} description={description} />
    </div>
  );
}

export { HandleField };
