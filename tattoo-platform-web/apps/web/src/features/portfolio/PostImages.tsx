import type { ReactElement } from "react";
import { useCallback, useLayoutEffect, useRef, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { TextField } from "@/ui/TextField.tsx";

import { MediaUploader } from "./MediaUploader.tsx";
import { MAX_POST_IMAGES } from "./portfolioQueries.ts";
import type { UploadItem } from "./uploadSteps.ts";
import type { UseUpload } from "./useUpload.ts";

type Direction = "earlier" | "later";

interface ImageControlsProps {
  item: UploadItem;
  index: number;
  total: number;
  alt: string;
  onAlt: (id: string, alt: string) => void;
  onMove: (id: string, toIndex: number, direction: Direction) => void;
  onRemove: (id: string) => void;
}

/**
 * Under one image: which one it is, its alt text, and earlier, later and remove. Buttons, never a drag
 * (DESIGN.md section 11), each naming its image for a screen reader.
 */
function ImageControls({ item, index, total, alt, onAlt, onMove, onRemove }: ImageControlsProps): ReactElement {
  const number = index + 1;
  const changeAlt = useCallback(
    (value: string) => {
      onAlt(item.id, value);
    },
    [item.id, onAlt],
  );
  const earlier = useCallback(() => {
    onMove(item.id, index - 1, "earlier");
  }, [index, item.id, onMove]);
  const later = useCallback(() => {
    onMove(item.id, index + 1, "later");
  }, [index, item.id, onMove]);
  const remove = useCallback(() => {
    onRemove(item.id);
  }, [item.id, onRemove]);
  return (
    <>
      <p className="text-sm font-medium text-muted-foreground">{m.post_image_label({ number, total })}</p>
      <TextField
        label={m.post_image_alt_label({ number })}
        description={m.post_image_alt_hint()}
        value={alt}
        onChange={changeAlt}
      />
      <div className="flex flex-wrap gap-2">
        <Button
          data-move={`${item.id}:earlier`}
          aria-label={m.post_image_earlier_named({ number })}
          isDisabled={index === 0}
          onPress={earlier}
        >
          {m.post_image_earlier()}
        </Button>
        <Button
          data-move={`${item.id}:later`}
          aria-label={m.post_image_later_named({ number })}
          isDisabled={index === total - 1}
          onPress={later}
        >
          {m.post_image_later()}
        </Button>
        <Button aria-label={m.post_image_remove_named({ number })} onPress={remove}>
          {m.media_remove()}
        </Button>
      </div>
    </>
  );
}

/**
 * After a move the image's row is moved in the DOM and its button loses focus: give it back to the same
 * button, or to the other one when the image reached an end and this one is now disabled.
 */
function useFocusAfterMove(): {
  list: React.RefObject<HTMLDivElement | null>;
  remember: (id: string, direction: Direction) => void;
} {
  const list = useRef<HTMLDivElement>(null);
  const target = useRef<{ id: string; direction: Direction } | undefined>(undefined);
  useLayoutEffect(() => {
    const wanted = target.current;
    if (wanted === undefined || list.current === null) {
      return;
    }
    target.current = undefined;
    const find = (direction: Direction): HTMLButtonElement | undefined =>
      list.current?.querySelector<HTMLButtonElement>(`[data-move="${CSS.escape(`${wanted.id}:${direction}`)}"]`) ??
      undefined;
    const same = find(wanted.direction);
    (same?.disabled === false ? same : find(wanted.direction === "earlier" ? "later" : "earlier"))?.focus();
  });
  const remember = useCallback((id: string, direction: Direction) => {
    target.current = { id, direction };
  }, []);
  return { list, remember };
}

interface PostImagesProps {
  upload: UseUpload;
  alts: Readonly<Record<string, string>>;
  onAlt: (id: string, alt: string) => void;
  error: string | undefined;
}

/** The post's images in order, each with its alt text and move buttons, and the picker for more. */
function PostImages({ upload, alts, onAlt, error }: PostImagesProps): ReactElement {
  const { items, move, remove } = upload;
  const [announced, setAnnounced] = useState("");
  const { list, remember } = useFocusAfterMove();
  const total = items.length;
  const onMove = useCallback(
    (id: string, toIndex: number, direction: Direction) => {
      move(id, toIndex);
      remember(id, direction);
      setAnnounced(m.post_image_moved({ number: toIndex + 1, total }));
    },
    [move, remember, total],
  );
  const renderItem = useCallback(
    (item: UploadItem, index: number) => (
      <ImageControls
        item={item}
        index={index}
        total={total}
        alt={alts[item.id] ?? ""}
        onAlt={onAlt}
        onMove={onMove}
        onRemove={remove}
      />
    ),
    [alts, onAlt, onMove, remove, total],
  );
  return (
    <section aria-labelledby="post-images-title" className="flex flex-col gap-4">
      <h2 id="post-images-title" className="text-xl font-semibold">
        {m.post_images_title()}
      </h2>
      <div ref={list}>
        <MediaUploader
          upload={upload}
          addLabel={m.post_images_add()}
          hint={m.post_images_hint()}
          listLabel={m.post_images_title()}
          multiple
          isFull={items.filter((item) => item.state !== "failed").length >= MAX_POST_IMAGES}
          renderItem={renderItem}
        />
      </div>
      <p aria-live="polite" className="sr-only">
        {announced}
      </p>
      {error !== undefined && <ErrorNote>{error}</ErrorNote>}
    </section>
  );
}

export type { PostImagesProps };
export { PostImages };
