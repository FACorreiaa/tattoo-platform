import type { ReactElement } from "react";
import { useCallback, useId, useLayoutEffect, useRef } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { TextArea } from "@/ui/TextArea.tsx";

import type { CampaignKind } from "./campaignQueries.ts";

/** The placeholders the API fills in, typed exactly as it reads them. */
const COMMON_PLACEHOLDERS = ["{name}", "{tier}", "{discount}", "{studio}"] as const;
const GUEST_PLACEHOLDERS = ["{guest}", "{dates}"] as const;
const LINK_PLACEHOLDER = "{link}";

/** `{guest}` and `{dates}` only on a guest spot; `{link}` only on a new post, where the link field is. */
function placeholdersFor(kind: CampaignKind): readonly string[] {
  if (kind === "guest_spot") {
    return [...COMMON_PLACEHOLDERS, ...GUEST_PLACEHOLDERS];
  }
  return kind === "new_post" ? [...COMMON_PLACEHOLDERS, LINK_PLACEHOLDER] : COMMON_PLACEHOLDERS;
}

function Chip({ token, onInsert }: { token: string; onInsert: (token: string) => void }): ReactElement {
  const press = useCallback(() => {
    onInsert(token);
  }, [onInsert, token]);
  return (
    <Button variant="secondary" className="px-3 text-sm" onPress={press}>
      {token}
    </Button>
  );
}

interface BodyFieldProps {
  value: string;
  onChange: (value: string) => void;
  kind: CampaignKind;
  error?: string | undefined;
}

/**
 * The message, with a chip per placeholder. A chip puts its placeholder where the caret was (over any
 * selection), then gives focus back to the message with the caret just after it.
 */
function BodyField({ value, onChange, kind, error }: BodyFieldProps): ReactElement {
  const area = useRef<HTMLTextAreaElement>(null);
  const caret = useRef<number | undefined>(undefined);
  const hintId = useId();
  // After every render: once the inserted text is in the field, put the caret just after it.
  useLayoutEffect(() => {
    const element = area.current;
    const at = caret.current;
    if (element !== null && at !== undefined) {
      caret.current = undefined;
      element.focus();
      element.setSelectionRange(at, at);
    }
  });
  const insert = useCallback(
    (token: string) => {
      const start = area.current?.selectionStart ?? value.length;
      const end = area.current?.selectionEnd ?? start;
      caret.current = start + token.length;
      onChange(`${value.slice(0, start)}${token}${value.slice(end)}`);
    },
    [onChange, value],
  );
  return (
    <div className="flex flex-col gap-3">
      <TextArea label={m.campaign_body_label()} value={value} onChange={onChange} error={error} textAreaRef={area} />
      <fieldset aria-describedby={hintId} className="flex flex-col gap-2">
        <legend className="pb-2 text-sm font-medium text-muted-foreground">{m.campaign_placeholders_label()}</legend>
        <div className="flex flex-wrap gap-2">
          {placeholdersFor(kind).map((token) => (
            <Chip key={token} token={token} onInsert={insert} />
          ))}
        </div>
        <p id={hintId} className="text-sm text-muted-foreground">
          {m.campaign_placeholders_hint()}
        </p>
      </fieldset>
    </div>
  );
}

export type { BodyFieldProps };
export { BodyField };
