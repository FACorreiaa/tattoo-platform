import type { ReactElement } from "react";
import { useCallback, useState } from "react";

import { useActiveSession, useUploadsAvailable } from "@/features/session/activeSession.ts";

import { ProfileImageFields } from "./ProfileImageFields.tsx";
import { useProfileImages } from "./profileImages.ts";
import { ProfileLinks } from "./ProfileLinks.tsx";
import type { StudioProfile } from "./profileQueries.ts";
import { ProfileSaveBar } from "./ProfileSaveBar.tsx";
import { BioField, NameField } from "./ProfileTextFields.tsx";
import { useLinkRows } from "./useLinkRows.ts";
import { useProfileSave } from "./useProfileSave.ts";

/**
 * The studio's name and public profile: the cover and the logo, the bio (counted to 600), and up to 5 links in the
 * order they appear. Saving replaces the whole profile, so the current images are always sent with it, and
 * it waits while a new image is on its way. The name is sent only when it was edited here, so saving a bio
 * never undoes a rename made in another tab.
 */
function ProfileForm({ studioSlug, profile }: { studioSlug: string; profile: StudioProfile }): ReactElement {
  const images = useProfileImages(profile, useUploadsAvailable());
  const { name: currentName } = useActiveSession().studio;
  const [name, setName] = useState(currentName);
  const [bio, setBio] = useState(profile.bio);
  const links = useLinkRows(profile.links);
  const save = useProfileSave(studioSlug, links.rows);
  const { submit } = save;
  const press = useCallback(() => {
    const typed = name.trim();
    submit({
      ...(typed === currentName ? {} : { name: typed }),
      bio,
      links: links.rows.map(({ kind, value }) => ({ kind, value: value.trim() })),
      ...images.ids(),
    });
  }, [bio, currentName, images, links.rows, name, submit]);
  return (
    <div className="flex max-w-(--container-prose) flex-col gap-12">
      <NameField value={name} onChange={setName} error={save.errors.name} />
      <ProfileImageFields images={images} error={save.errors.images} />
      <BioField value={bio} onChange={setBio} error={save.errors.bio} />
      <ProfileLinks links={links} errors={save.errors} />
      <ProfileSaveBar save={save} imagesPending={images.pending} onSave={press} />
    </div>
  );
}

export { ProfileForm };
