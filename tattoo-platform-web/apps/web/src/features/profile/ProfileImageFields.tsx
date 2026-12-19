import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { ImageSlot } from "./ImageSlot.tsx";
import type { ProfileImages } from "./profileImages.ts";

/** The cover, then the logo, and why the API refused one of them when it did. */
function ProfileImageFields({ images, error }: { images: ProfileImages; error: string | undefined }): ReactElement {
  return (
    <>
      <ImageSlot
        upload={images.cover}
        title={m.profile_cover_title()}
        hint={m.profile_cover_hint()}
        addLabel={m.profile_cover_add()}
        replaceLabel={m.profile_cover_replace()}
        removeLabel={m.profile_cover_remove()}
      />
      <ImageSlot
        upload={images.logo}
        title={m.profile_logo_title()}
        hint={m.profile_logo_hint()}
        addLabel={m.profile_logo_add()}
        replaceLabel={m.profile_logo_replace()}
        removeLabel={m.profile_logo_remove()}
      />
      {error !== undefined && <ErrorNote>{error}</ErrorNote>}
    </>
  );
}

export { ProfileImageFields };
