import { useMemo } from "react";

import type { UploadItem, UseUpload } from "@/features/portfolio/useUpload.ts";
import { useUpload } from "@/features/portfolio/useUpload.ts";

import type { StudioProfile } from "./profileQueries.ts";

const FULL = 100;

/** A saved logo or cover as the uploader holds it: one ready image. */
function itemOf(image: StudioProfile["logo"]): UploadItem[] {
  return image === undefined ? [] : [{ ...image, id: image.mediaId, state: "ready", progress: FULL }];
}

/** The image's id to save: the ready one, or null to clear it. */
function readyId(upload: UseUpload): string | null {
  const [item] = upload.items;
  // oxlint-disable-next-line unicorn/no-null -- the API clears the image on null
  return item?.state === "ready" && item.mediaId !== undefined ? item.mediaId : null;
}

/** Still on its way, or failed: the profile cannot be saved with it, or it would be cleared. */
function blocks(upload: UseUpload): boolean {
  return upload.items.some((item) => item.state !== "ready");
}

interface ProfileImages {
  cover: UseUpload;
  logo: UseUpload;
  /** A new image is still on its way, or failed: saving now would clear it. */
  pending: boolean;
  /** The ids to save: each ready image, or null to clear it. */
  ids: () => { coverMediaId: string | null; logoMediaId: string | null };
}

/** The cover and the logo, each an uploader of one image that starts from the saved one. */
function useProfileImages(profile: StudioProfile): ProfileImages {
  const cover = useUpload("cover", { initial: useMemo(() => itemOf(profile.cover), [profile.cover]), max: 1 });
  const logo = useUpload("logo", { initial: useMemo(() => itemOf(profile.logo), [profile.logo]), max: 1 });
  return {
    cover,
    logo,
    pending: blocks(cover) || blocks(logo),
    ids: () => ({ coverMediaId: readyId(cover), logoMediaId: readyId(logo) }),
  };
}

export type { ProfileImages };
export { useProfileImages };
