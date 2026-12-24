import type { ReactElement } from "react";
import { useCallback, useId } from "react";

import { MediaUploader } from "@/features/portfolio/MediaUploader.tsx";
import type { UploadItem, UseUpload } from "@/features/portfolio/useUpload.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

interface ImageSlotProps {
  upload: UseUpload;
  title: string;
  hint?: string | undefined;
  addLabel: string;
  replaceLabel: string;
  removeLabel: string;
}

function RemoveButton({
  id,
  label,
  onRemove,
}: {
  id: string;
  label: string;
  onRemove: (id: string) => void;
}): ReactElement {
  const remove = useCallback(() => {
    onRemove(id);
  }, [id, onRemove]);
  return (
    <div>
      <Button onPress={remove}>{label}</Button>
    </div>
  );
}

/** The cover or the logo: the current image with a way to remove it, and the picker to choose or replace it. */
function ImageSlot({ upload, title, hint, addLabel, replaceLabel, removeLabel }: ImageSlotProps): ReactElement {
  const titleId = useId();
  const { remove } = upload;
  const renderItem = useCallback(
    // The saved image is removed by name ("Remover capa"); a new file that failed is let go with "Remover".
    (item: UploadItem) => (
      <RemoveButton id={item.id} label={item.state === "ready" ? removeLabel : m.media_remove()} onRemove={remove} />
    ),
    [remove, removeLabel],
  );
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-4">
      <h2 id={titleId} className="text-xl font-semibold">
        {title}
      </h2>
      <MediaUploader
        upload={upload}
        addLabel={upload.items.some((item) => item.state === "ready") ? replaceLabel : addLabel}
        hint={hint}
        listLabel={title}
        renderItem={renderItem}
      />
    </section>
  );
}

export type { ImageSlotProps };
export { ImageSlot };
