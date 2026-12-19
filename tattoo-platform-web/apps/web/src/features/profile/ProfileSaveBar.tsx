import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { ProfileSave } from "./useProfileSave.ts";

interface ProfileSaveBarProps {
  save: ProfileSave;
  /** A new image is on its way: saving waits, and the line under the button says why. A failed one never blocks. */
  imagesPending: boolean;
  onSave: () => void;
}

/** "Guardar", the page's one primary action, and what happened when it was pressed. */
function ProfileSaveBar({ save, imagesPending, onSave }: ProfileSaveBarProps): ReactElement {
  return (
    <div className="flex flex-col gap-4">
      <div>
        <Button variant="primary" isDisabled={imagesPending} isPending={save.isPending} onPress={onSave}>
          {m.profile_save()}
        </Button>
      </div>
      {imagesPending && <p className="text-sm text-muted-foreground">{m.profile_images_wait()}</p>}
      {save.formError !== undefined && <ErrorNote>{save.formError}</ErrorNote>}
      {save.saved && <output className="text-base text-foreground">{m.profile_saved()}</output>}
    </div>
  );
}

export { ProfileSaveBar };
