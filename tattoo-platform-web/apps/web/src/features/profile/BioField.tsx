import type { ReactElement } from "react";

import { characterCount } from "@/features/portfolio/portfolioQueries.ts";
import { m } from "@/paraglide/messages.js";
import { TextArea } from "@/ui/TextArea.tsx";

import { MAX_BIO } from "./profileQueries.ts";

interface BioFieldProps {
  value: string;
  onChange: (value: string) => void;
  error: string | undefined;
}

/** The bio, line breaks kept, with a count of its characters against the 600 the API allows. */
function BioField({ value, onChange, error }: BioFieldProps): ReactElement {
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

export { BioField };
