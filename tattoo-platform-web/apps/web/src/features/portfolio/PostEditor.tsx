import type { ReactElement } from "react";
import { useCallback, useMemo, useState } from "react";

import type { Post } from "./portfolioQueries.ts";
import { MAX_POST_IMAGES } from "./portfolioQueries.ts";
import { PostActions } from "./PostActions.tsx";
import type { PostNote, PostText } from "./postForm.ts";
import { altsOf, fieldsOf, itemsOf, readinessOf, withStyles } from "./postForm.ts";
import { PostImages } from "./PostImages.tsx";
import { PostTextFields } from "./PostTextFields.tsx";
import { usePhotoTipos } from "./usePhotoTipos.ts";
import { usePostSave } from "./usePostSave.ts";
import { usePostTags } from "./usePostTags.ts";
import { useUpload } from "./useUpload.ts";

interface PostEditorProps {
  studioSlug: string;
  /** The saved post being edited; a new post when left out. */
  post?: Post | undefined;
  /** A new post was created: it now has its own address. */
  onCreated?: ((post: Post, note: PostNote) => void) | undefined;
  /** Said once under the buttons when the editor opens, after a create moved it to the post's address. */
  initialNote?: PostNote | undefined;
}

interface PostTextState extends PostText {
  setTitle: (value: string) => void;
  setCaption: (value: string) => void;
  setCredit: (value: string) => void;
}

/**
 * The text as the artist types it. A guest's spot name is not in `/me`, so the credit starts empty (ruling P1),
 * and a guest must fill it before publishing (ruling 9).
 */
function usePostText(post: Post | undefined): PostTextState {
  const [title, setTitle] = useState(post?.title ?? "");
  const [caption, setCaption] = useState(post?.caption ?? "");
  const [credit, setCredit] = useState(post?.credit ?? "");
  return useMemo(() => ({ title, caption, credit, setTitle, setCaption, setCredit }), [caption, credit, title]);
}

/**
 * A post's images in order, each with its alt text, Tipo and earlier/later buttons, then the title, the
 * caption (counted to 2200), the credit, the tags, and the actions. Images are sent as the whole ordered list; the server
 * applies the difference (ruling T10).
 */
function PostEditor({ studioSlug, post, onCreated, initialNote }: PostEditorProps): ReactElement {
  const upload = useUpload("post", { initial: useMemo(() => itemsOf(post), [post]), max: MAX_POST_IMAGES });
  const text = usePostText(post);
  const [alts, setAlts] = useState<Record<string, string>>(() => altsOf(post));
  const changeAlt = useCallback((id: string, alt: string) => {
    setAlts((current) => ({ ...current, [id]: alt }));
  }, []);
  const tags = usePostTags(studioSlug, post);
  const tipos = usePhotoTipos(studioSlug, post);
  const { toSend } = tags;
  const fields = useCallback(
    () => withStyles(fieldsOf(text, upload.items, { alts, tipos: tipos.chosen }), toSend),
    [alts, text, tipos.chosen, toSend, upload.items],
  );
  const save = usePostSave({ studioSlug, post, fields, onCreated, initialNote });
  const { creditRequired } = save;
  const saved = useMemo(() => (post === undefined ? undefined : { id: post.id, state: post.state }), [post]);
  return (
    <div className="flex max-w-(--container-prose) flex-col gap-12">
      <PostImages upload={upload} alts={alts} onAlt={changeAlt} tipos={tipos} error={save.errors.images} />
      <PostTextFields text={text} errors={save.errors} creditRequired={creditRequired} tags={tags} />
      <PostActions
        studioSlug={studioSlug}
        saved={saved}
        readiness={readinessOf(upload.items)}
        hasImages={upload.items.length > 0}
        creditMissing={creditRequired && text.credit.trim() === ""}
        save={save}
      />
    </div>
  );
}

export type { PostEditorProps };

export { PostEditor };
