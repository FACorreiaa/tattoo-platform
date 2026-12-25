import type { ReactElement, SubmitEvent } from "react";
import { useCallback, useMemo, useState } from "react";

import type { Post } from "@/features/portfolio/portfolioQueries.ts";
import { characterCount, MAX_CAPTION, srcSetOf } from "@/features/portfolio/portfolioQueries.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { TextArea } from "@/ui/TextArea.tsx";

import type { CrosspostView } from "./instagramQueries.ts";

type Shape = NonNullable<CrosspostView["shape"]>;

/** Two photos beside each other on a phone, three from there up. */
const PREVIEW_SIZES = "(min-width: 40rem) 14rem, 45vw";

/** One photo as Instagram will crop it: around its middle, in the shape of the first. */
function Preview({ image, shape }: { image: Post["media"][number]; shape: Shape }): ReactElement {
  const style = useMemo(() => ({ aspectRatio: `${shape.width} / ${shape.height}` }), [shape.height, shape.width]);
  return (
    <li>
      <img
        src={image.sources.at(-1)?.url}
        srcSet={srcSetOf(image.sources)}
        sizes={PREVIEW_SIZES}
        alt={image.alt}
        style={style}
        className="w-full rounded-sm bg-card object-cover"
      />
    </li>
  );
}

interface CrosspostFormProps {
  post: Post;
  shape: Shape;
  username: string | undefined;
  isPending: boolean;
  failure: string | undefined;
  onSend: (caption: string) => void;
  onCancel: () => void;
}

/** The post as it will be on Instagram: every photo cropped, and a caption of its own, to change or leave. */
function CrosspostForm({
  post,
  shape,
  username,
  isPending,
  failure,
  onSend,
  onCancel,
}: CrosspostFormProps): ReactElement {
  const [caption, setCaption] = useState(post.caption);
  const count = characterCount(caption);
  const isTooLong = count > MAX_CAPTION;
  const submit = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      if (!isTooLong) {
        onSend(caption);
      }
    },
    [caption, isTooLong, onSend],
  );
  return (
    <form onSubmit={submit} className="flex flex-col gap-6">
      <div className="flex flex-col gap-3">
        <ul aria-label={m.instagram_preview()} className="grid grid-cols-2 gap-2 sm:grid-cols-3">
          {post.media.map((image) => (
            <Preview key={image.mediaId} image={image} shape={shape} />
          ))}
        </ul>
        <p className="text-sm text-muted-foreground">
          {post.media.length > 1 ? m.instagram_preview_hint_many() : m.instagram_preview_hint()}
        </p>
      </div>
      <TextArea
        label={m.instagram_caption_label()}
        description={m.common_character_count({ count, max: MAX_CAPTION })}
        value={caption}
        onChange={setCaption}
        error={isTooLong ? m.instagram_error_caption() : undefined}
      />
      <div className="flex flex-col gap-2 text-base text-muted-foreground">
        {username === undefined ? undefined : (
          <p className="wrap-anywhere">{m.instagram_goes_to({ account: `@${username}` })}</p>
        )}
        <p>{m.instagram_stays()}</p>
      </div>
      {failure === undefined ? undefined : <ErrorNote>{failure}</ErrorNote>}
      <div className="flex flex-wrap gap-3">
        <Button type="submit" variant="secondary" isDisabled={isTooLong} isPending={isPending}>
          {m.instagram_send()}
        </Button>
        <Button isDisabled={isPending} onPress={onCancel}>
          {m.common_cancel()}
        </Button>
      </div>
    </form>
  );
}

export { CrosspostForm };
