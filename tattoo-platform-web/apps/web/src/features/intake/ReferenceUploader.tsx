import type { ReactElement } from "react";
import { useCallback, useEffect, useId, useRef } from "react";

import { Progress } from "@/components/ui/progress.tsx";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { FileButton } from "@/ui/FileButton.tsx";

import { loadSendReference } from "./loadSendReference.ts";
import { ReferenceImage } from "./ReferenceImage.tsx";
import type { ReferenceItem } from "./references.ts";
import { ACCEPTED_TYPES, MAX_REFERENCES } from "./references.ts";
import type { UseReferenceUploads } from "./useReferenceUploads.ts";

const ACCEPT = ACCEPTED_TYPES.join(",");

/** How an image is doing: on its way, there, or why it is not. */
function ReferenceState({ item, name }: { item: ReferenceItem; name: string }): ReactElement {
  if (item.state === "uploading") {
    return <Progress value={item.progress} aria-label={name} />;
  }
  if (item.error !== undefined) {
    return <ErrorNote>{item.error}</ErrorNote>;
  }
  return <output className="text-sm text-muted-foreground">{m.intake_refs_sent()}</output>;
}

interface ReferenceTileProps {
  item: ReferenceItem;
  number: number;
  isDisabled: boolean;
  onRemove: (id: string) => void;
}

function ReferenceTile({ item, number, isDisabled, onRemove }: ReferenceTileProps): ReactElement {
  const text = String(number);
  const remove = useCallback(() => {
    onRemove(item.id);
  }, [item.id, onRemove]);
  return (
    <li className="flex items-center gap-4">
      <div className="w-24 shrink-0">
        <ReferenceImage item={item} number={number} />
      </div>
      <div className="flex min-w-0 flex-1 flex-col items-start gap-2">
        <ReferenceState item={item} name={m.intake_refs_name({ number: text })} />
        <Button isDisabled={isDisabled} onPress={remove}>
          {m.intake_refs_remove({ number: text })}
        </Button>
      </div>
    </li>
  );
}

interface ReferenceUploaderProps {
  uploads: UseReferenceUploads;
  /** The images stay as they are, while a request with them is on its way. */
  isDisabled: boolean;
}

/** Up to three images of what the visitor has in mind, sent as they are added. */
function ReferenceUploader({ uploads, isDisabled }: ReferenceUploaderProps): ReactElement {
  const { items, refusal, lost, unavailable, add, remove } = uploads;
  const labelId = useId();
  const hintId = useId();
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    // Before there is an image to send, so that a deploy meanwhile does not take the code away.
    void loadSendReference();
  }, []);
  const removeAndStay = useCallback(
    (id: string) => {
      // The button pressed goes with its image: focus stays with the images.
      heading.current?.focus();
      remove(id);
    },
    [remove],
  );
  return (
    <section aria-labelledby={labelId} className="flex flex-col items-start gap-4">
      <div className="flex flex-col gap-2">
        <h2
          ref={heading}
          id={labelId}
          tabIndex={-1}
          data-needs-answer={lost === undefined ? undefined : true}
          className="text-sm font-medium text-muted-foreground"
        >
          {m.intake_refs_label()}
        </h2>
        <p id={hintId} className="text-sm text-muted-foreground">
          {m.intake_refs_hint({ max: String(MAX_REFERENCES) })}
        </p>
      </div>
      {lost !== undefined && <ErrorNote>{lost}</ErrorNote>}
      {items.length > 0 && (
        <ul className="flex w-full flex-col gap-4">
          {items.map((item, index) => (
            <ReferenceTile
              key={item.id}
              item={item}
              number={index + 1}
              isDisabled={isDisabled}
              onRemove={removeAndStay}
            />
          ))}
        </ul>
      )}
      {unavailable ? (
        <p className="text-base">{m.intake_refs_unavailable()}</p>
      ) : (
        <FileButton
          multiple
          label={m.intake_refs_add()}
          accept={ACCEPT}
          onFiles={add}
          isDisabled={isDisabled || items.length >= MAX_REFERENCES}
          describedBy={hintId}
        />
      )}
      {refusal !== undefined && <ErrorNote>{refusal}</ErrorNote>}
    </section>
  );
}

export { ReferenceUploader };
