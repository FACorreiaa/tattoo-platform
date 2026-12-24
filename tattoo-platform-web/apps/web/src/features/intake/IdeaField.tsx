import type { ReactElement } from "react";

import { lengthOf } from "@/lib/textRules.ts";
import { m } from "@/paraglide/messages.js";
import type { TextAreaProps } from "@/ui/TextArea.tsx";
import { TextArea } from "@/ui/TextArea.tsx";

import { ideaOf, MAX_IDEA } from "./checks.ts";

interface IdeaFieldProps extends Pick<TextAreaProps, "error" | "onChange"> {
  value: string;
}

/** The idea in the visitor's words, with how much of the room is used, counted as the API counts. */
function IdeaField({ value, onChange, error }: IdeaFieldProps): ReactElement {
  const idea = ideaOf(value);
  return (
    <TextArea
      label={m.intake_idea_label()}
      name="idea"
      value={value}
      onChange={onChange}
      error={error}
      description={m.common_character_count({ count: String(lengthOf(idea)), max: String(MAX_IDEA) })}
    />
  );
}

export { IdeaField };
