import type { ReactElement, ReactNode } from "react";
import { useCallback, useId } from "react";

import { Progress } from "@/components/ui/progress.tsx";
import { cn } from "@/lib/cn.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { FileButton } from "@/ui/FileButton.tsx";

import { ACCEPTED_TYPES, smallestSource, srcSetOf } from "./portfolioQueries.ts";
import type { UploadItem, UseUpload } from "./useUpload.ts";

const ACCEPT = ACCEPTED_TYPES.join(",");
/** The thumbnail's box, `size-20`: the browser picks the variant for it. */
const THUMB_PX = 80;
const THUMB_SIZES = `${THUMB_PX}px`;

/**
 * The image as a small square: its smallest variant once ready (the console path), the picked file
 * while it is on its way, and a `card` square before either exists. Decorative: the row says which image
 * it is, and the artist's alt text belongs to the public page.
 */
function UploadThumb({ item, className }: { item: UploadItem; className?: string | undefined }): ReactElement {
  const source = smallestSource(item.sources);
  const box = cn("size-20 shrink-0 rounded-sm bg-card object-cover", className);
  if (source !== undefined) {
    return (
      <img
        src={source.url}
        srcSet={srcSetOf(item.sources)}
        sizes={THUMB_SIZES}
        width={item.width ?? source.width}
        height={item.height ?? source.height}
        alt=""
        loading="lazy"
        className={box}
      />
    );
  }
  if (item.preview !== undefined) {
    return <img src={item.preview} width={THUMB_PX} height={THUMB_PX} alt="" className={box} />;
  }
  return <span aria-hidden="true" className={box} />;
}

/** Where the image stands, in words: a bar and the percent while it uploads, then processing, stalled or failed. */
function UploadStatus({
  item,
  onPollAgain,
}: {
  item: UploadItem;
  onPollAgain: (id: string) => void;
}): ReactElement | undefined {
  const pollAgain = useCallback(() => {
    onPollAgain(item.id);
  }, [item.id, onPollAgain]);
  if (item.state === "uploading") {
    return (
      <div className="flex flex-col gap-2">
        <Progress value={item.progress} aria-label={m.media_upload_progress()} />
        <p className="text-sm text-muted-foreground tabular-nums">{m.media_uploading({ percent: item.progress })}</p>
      </div>
    );
  }
  if (item.state === "processing") {
    return <output className="text-sm text-muted-foreground">{m.media_processing()}</output>;
  }
  if (item.state === "stalled") {
    return (
      <div className="flex flex-col items-start gap-2">
        <output className="text-sm text-muted-foreground">{m.media_stalled()}</output>
        <Button onPress={pollAgain}>{m.media_check_again()}</Button>
      </div>
    );
  }
  if (item.state === "failed") {
    return (
      <div className="flex flex-col gap-1">
        {item.fileName !== undefined && <p className="text-sm break-all text-muted-foreground">{item.fileName}</p>}
        <ErrorNote>{item.error ?? m.media_failed_processing()}</ErrorNote>
      </div>
    );
  }
  // Ready: the thumbnail says it all.
  return undefined;
}

interface MediaUploaderProps {
  upload: UseUpload;
  /** The picker's words: "Adicionar imagens", "Escolher capa"… */
  addLabel: string;
  /** Under the picker, when there is something to know: the accepted types and sizes. */
  hint?: string | undefined;
  /** Names the list of images for screen readers. */
  listLabel: string;
  multiple?: boolean | undefined;
  /** The picker is offered while this is false. */
  isFull?: boolean | undefined;
  /** What goes under each image's status: for a post its alt text and move buttons, else a remove button. */
  renderItem: (item: UploadItem, index: number) => ReactNode;
}

/**
 * The images being uploaded, each with its thumbnail and where it stands, and the picker. When the server
 * has no blob store the picker gives way to a calm note: nothing is wrong with what the artist did.
 */
function MediaUploader({
  upload,
  addLabel,
  hint,
  listLabel,
  multiple = false,
  isFull = false,
  renderItem,
}: MediaUploaderProps): ReactElement {
  const hintId = useId();
  const { items, add, pollAgain, unavailable } = upload;
  return (
    <div className="flex flex-col gap-4">
      {items.length > 0 && (
        <ol aria-label={listLabel} className="flex flex-col divide-y divide-border border-y border-border">
          {items.map((item, index) => (
            <li key={item.id} className="flex flex-wrap items-start gap-4 py-4">
              <UploadThumb item={item} />
              <div className="flex min-w-0 flex-1 basis-40 flex-col gap-3">
                <UploadStatus item={item} onPollAgain={pollAgain} />
                {renderItem(item, index)}
              </div>
            </li>
          ))}
        </ol>
      )}
      {unavailable ? (
        <output className="max-w-(--container-prose) text-base text-muted-foreground">{m.media_unavailable()}</output>
      ) : (
        !isFull && (
          <div className="flex flex-col items-start gap-2">
            <FileButton
              label={addLabel}
              accept={ACCEPT}
              multiple={multiple}
              onFiles={add}
              describedBy={hint === undefined ? undefined : hintId}
            />
            {hint !== undefined && (
              <p id={hintId} className="text-sm text-muted-foreground">
                {hint}
              </p>
            )}
          </div>
        )
      )}
    </div>
  );
}

export type { MediaUploaderProps };
export { MediaUploader, UploadThumb };
