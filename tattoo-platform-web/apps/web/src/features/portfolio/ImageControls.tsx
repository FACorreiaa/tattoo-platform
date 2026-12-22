import type { ReactElement } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { TextField } from "@/ui/TextField.tsx";

import { PhotoTipo } from "./PhotoTipo.tsx";
import type { UploadItem } from "./uploadSteps.ts";
import type { PhotoTipos } from "./usePhotoTipos.ts";

type Direction = "earlier" | "later";

interface ImageControlsProps {
  item: UploadItem;
  index: number;
  total: number;
  alt: string;
  onAlt: (id: string, alt: string) => void;
  tipos: PhotoTipos;
  onMove: (id: string, toIndex: number, direction: Direction) => void;
  onRemove: (id: string) => void;
}

/**
 * Under one image: which one it is, its alt text, its Tipo, and earlier, later and remove. Buttons, never a drag
 * (DESIGN.md section 11), each naming its image for a screen reader.
 */
function ImageControls(props: ImageControlsProps): ReactElement {
  const { item, index, total, alt, onAlt, tipos, onMove, onRemove } = props;
  const number = index + 1;
  const { choose, values } = tipos;
  const tipo = tipos.chosen[item.id] ?? "";
  const changeTipo = useCallback(
    (styleId: string) => {
      choose(item.id, styleId);
    },
    [choose, item.id],
  );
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
      {values !== undefined && (
        <PhotoTipo
          number={number}
          value={tipo}
          onChange={changeTipo}
          values={values}
          archivedName={tipos.archivedName(tipo)}
        />
      )}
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

export type { Direction, ImageControlsProps };
export { ImageControls };
