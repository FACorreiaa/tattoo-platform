import type { ReactElement } from "react";
import { useCallback, useState } from "react";

import { useUploadsAvailable } from "@/features/session/activeSession.ts";

import { BioField } from "./BioField.tsx";
import { ProfileImageFields } from "./ProfileImageFields.tsx";
import { useProfileImages } from "./profileImages.ts";
import { ProfileLinks } from "./ProfileLinks.tsx";
import type { StudioProfile } from "./profileQueries.ts";
import { ProfileSaveBar } from "./ProfileSaveBar.tsx";
import { useLinkRows } from "./useLinkRows.ts";
import { useProfileSave } from "./useProfileSave.ts";

/**
 * The studio's public profile: the cover and the logo, the bio (counted to 600), and up to 5 links in the
 * order they appear. Saving replaces the whole profile, so the current images are always sent with it, and
 * it waits while a new image is on its way.
 */
function ProfileForm({ studioSlug, profile }: { studioSlug: string; profile: StudioProfile }): ReactElement {
  const images = useProfileImages(profile, useUploadsAvailable());
  const [bio, setBio] = useState(profile.bio);
  const links = useLinkRows(profile.links);
  const save = useProfileSave(studioSlug, links.rows);
  const { submit } = save;
  const press = useCallback(() => {
    submit({
      bio,
      links: links.rows.map(({ kind, value }) => ({ kind, value: value.trim() })),
      ...images.ids(),
    });
  }, [bio, images, links.rows, submit]);
  return (
    <div className="flex max-w-(--container-prose) flex-col gap-12">
      <ProfileImageFields images={images} error={save.errors.images} />
      <BioField value={bio} onChange={setBio} error={save.errors.bio} />
      <ProfileLinks links={links} errors={save.errors} />
      <ProfileSaveBar save={save} imagesPending={images.pending} onSave={press} />
    </div>
  );
}

export { ProfileForm };
