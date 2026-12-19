import { useMemo } from "react";

import type { UploadItem, UseUpload } from "@/features/portfolio/useUpload.ts";
import { useUpload } from "@/features/portfolio/useUpload.ts";

import type { StudioProfile } from "./profileQueries.ts";

const FULL = 100;

/** A saved logo or cover as the uploader holds it: one ready image. */
function itemOf(image: StudioProfile["logo"]): UploadItem[] {
  return image === undefined ? [] : [{ ...image, id: image.mediaId, state: "ready", progress: FULL }];
}

/**
 * The image's id to save: the ready one, which stays the saved image until a new one is ready, or null once
 * it was removed.
 */
function readyId(upload: UseUpload): string | null {
  const item = upload.items.find((candidate) => candidate.state === "ready");
  // oxlint-disable-next-line unicorn/no-null -- the API clears the image on null
  return item?.mediaId ?? null;
}

/** A new image still on its way: saving waits for it. A failed one does not block: the saved image stays. */
function blocks(upload: UseUpload): boolean {
  return upload.items.some(
    (item) => item.state === "uploading" || item.state === "processing" || item.state === "stalled",
  );
}

interface ProfileImages {
  cover: UseUpload;
  logo: UseUpload;
  /** A new image is still on its way: saving now would keep the old one. */
  pending: boolean;
  /** The ids to save: each ready image, or null to clear it. */
  ids: () => { coverMediaId: string | null; logoMediaId: string | null };
}

/**
 * The cover and the logo, each an uploader of one image that starts from the saved one. Without uploads
 * (`available` false, ruling T26) both say so from the start and never send a file; the saved ids still save.
 */
function useProfileImages(profile: StudioProfile, available = true): ProfileImages {
  const cover = useUpload("cover", {
    initial: useMemo(() => itemOf(profile.cover), [profile.cover]),
    max: 1,
    available,
  });
  const logo = useUpload("logo", { initial: useMemo(() => itemOf(profile.logo), [profile.logo]), max: 1, available });
  return {
    cover,
    logo,
    pending: blocks(cover) || blocks(logo),
    ids: () => ({ coverMediaId: readyId(cover), logoMediaId: readyId(logo) }),
  };
}

export type { ProfileImages };
export { useProfileImages };
