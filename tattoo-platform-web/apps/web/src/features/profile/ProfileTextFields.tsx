import type { ReactElement } from "react";

import { characterCount } from "@/features/portfolio/portfolioQueries.ts";
import { m } from "@/paraglide/messages.js";
import { TextArea } from "@/ui/TextArea.tsx";
import { TextField } from "@/ui/TextField.tsx";

import { MAX_BIO } from "./profileQueries.ts";

interface TextProps {
  value: string;
  onChange: (value: string) => void;
  error: string | undefined;
}

/** The studio's name, which every page and email shows. The page's address stays as it is. */
function NameField({ value, onChange, error }: TextProps): ReactElement {
  return (
    <TextField
      label={m.profile_name_label()}
      description={m.profile_name_hint()}
      autoComplete="off"
      isRequired
      value={value}
      onChange={onChange}
      error={error}
    />
  );
}

/** The bio, line breaks kept, with a count of its characters against the 600 the API allows. */
function BioField({ value, onChange, error }: TextProps): ReactElement {
  return (
    <TextArea
      label={m.profile_bio_label()}
      description={m.common_character_count({ count: characterCount(value), max: MAX_BIO })}
      value={value}
      onChange={onChange}
      error={error}
    />
  );
}

export { BioField, NameField };
