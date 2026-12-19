import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { TextArea } from "@/ui/TextArea.tsx";
import { TextField } from "@/ui/TextField.tsx";

import { characterCount, MAX_CAPTION } from "./portfolioQueries.ts";
import type { PostErrors, PostText } from "./postForm.ts";
import { StylePicker } from "./StylePicker.tsx";
import type { PostStyles } from "./usePostStyles.ts";

interface PostTextFieldsProps {
  text: PostText & {
    setTitle: (value: string) => void;
    setCaption: (value: string) => void;
    setCredit: (value: string) => void;
  };
  errors: PostErrors;
  /** The caller is a guest: the credit is asked for before publishing. */
  creditRequired: boolean;
  styles: PostStyles;
}

/** The title, the caption (counted to 2200), the credit, and the style tags. */
function PostTextFields({ text, errors, creditRequired, styles }: PostTextFieldsProps): ReactElement {
  const { setTitle, setCaption, setCredit } = text;
  return (
    <div className="flex flex-col gap-6">
      <TextField
        label={m.post_title_label()}
        description={m.post_title_hint()}
        value={text.title}
        onChange={setTitle}
        error={errors.title}
      />
      <TextArea
        label={m.post_caption_label()}
        description={m.common_character_count({ count: characterCount(text.caption), max: MAX_CAPTION })}
        value={text.caption}
        onChange={setCaption}
        error={errors.caption}
      />
      <TextField
        label={m.post_credit_label()}
        description={creditRequired ? m.post_credit_guest_hint() : m.post_credit_hint()}
        value={text.credit}
        onChange={setCredit}
        error={errors.credit}
      />
      <StylePicker styles={styles} error={errors.styles} />
    </div>
  );
}

export type { PostTextFieldsProps };
export { PostTextFields };
