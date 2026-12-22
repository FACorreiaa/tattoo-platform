import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { TextArea } from "@/ui/TextArea.tsx";
import { TextField } from "@/ui/TextField.tsx";

import { characterCount, MAX_CAPTION } from "./portfolioQueries.ts";
import type { PostErrors, PostText } from "./postForm.ts";
import { TagPicker } from "./TagPicker.tsx";
import type { PostTags } from "./usePostTags.ts";

interface PostTextFieldsProps {
  text: PostText & {
    setTitle: (value: string) => void;
    setCaption: (value: string) => void;
    setCredit: (value: string) => void;
  };
  errors: PostErrors;
  /** The caller is a guest: the credit is asked for before publishing. */
  creditRequired: boolean;
  tags: PostTags;
}

/** The title, the caption (counted to 2200), the credit, and the tags. */
function PostTextFields({ text, errors, creditRequired, tags }: PostTextFieldsProps): ReactElement {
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
      <TagPicker tags={tags} error={errors.styles} />
    </div>
  );
}

export type { PostTextFieldsProps };
export { PostTextFields };
