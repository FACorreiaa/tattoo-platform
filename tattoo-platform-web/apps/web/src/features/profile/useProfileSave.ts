import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useCallback, useState } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { characterCount, portfolioFailureMessage } from "@/features/portfolio/portfolioQueries.ts";
import { useRenamed } from "@/features/session/useMe.ts";
import { codeOf, isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { LinkRow } from "./linkKinds.ts";
import { KIND_ERRORS } from "./linkKinds.ts";
import type { StudioProfileInput } from "./profileQueries.ts";
import { LinkRefusedError, MAX_BIO, MAX_NAME, profileQuery, saveProfile } from "./profileQueries.ts";

interface ProfileErrors {
  name?: string;
  bio?: string;
  links?: string;
  link?: { index: number; message: string };
  images?: string;
}

interface ProfileSave {
  /** Checks the name and the bio, then sends the whole profile. */
  submit: (input: StudioProfileInput) => void;
  errors: ProfileErrors;
  saved: boolean;
  isPending: boolean;
  /** A refusal no field owns, in words. */
  formError: string | undefined;
}

/** The refusals said next to a field; any other is said below the button. */
const FIELD_CODES: ReadonlySet<string> = new Set([
  "invalid_name",
  "invalid_bio",
  "invalid_links",
  "invalid_link",
  "media_not_found",
]);

/** Where a refusal belongs: a link named by its index, the name, the bio, the links, or the images. */
function errorsOf(error: Error, links: readonly LinkRow[]): ProfileErrors {
  if (error instanceof LinkRefusedError && error.index !== undefined) {
    const kind = links[error.index]?.kind ?? "website";
    return { link: { index: error.index, message: KIND_ERRORS[kind]() } };
  }
  switch (codeOf(error) ?? "") {
    case "invalid_name": {
      return { name: m.profile_error_name() };
    }
    case "invalid_bio": {
      return { bio: m.profile_error_bio() };
    }
    case "invalid_links": {
      return { links: m.profile_error_links() };
    }
    case "media_not_found": {
      return { images: m.media_error_not_found() };
    }
    default: {
      return {};
    }
  }
}

/** What the API would refuse, found before asking it. A name left out is not being changed. */
function checkedErrors({ name, bio }: StudioProfileInput): ProfileErrors {
  const badName = typeof name === "string" && (name === "" || characterCount(name) > MAX_NAME);
  return {
    ...(badName ? { name: m.profile_error_name() } : {}),
    ...(characterCount(bio) > MAX_BIO ? { bio: m.profile_error_bio() } : {}),
  };
}

/** Saves the studio's profile (`PUT /studio/profile`) and says what happened, next to the field it concerns. */
function useProfileSave(studioSlug: string, links: readonly LinkRow[]): ProfileSave {
  const queryClient = useQueryClient();
  const renamed = useRenamed();
  const [errors, setErrors] = useState<ProfileErrors>({});
  const [saved, setSaved] = useState(false);
  const save = useMutation({
    mutationFn: saveProfile,
    onSuccess: (profile, { name }) => {
      queryClient.setQueryData(profileQuery(studioSlug).queryKey, profile);
      if (typeof name === "string") {
        renamed(studioSlug, name);
      }
      setSaved(true);
    },
    onError: (error) => {
      setErrors(errorsOf(error, links));
    },
  });
  useRecheckWhenLost(save.error);
  const { isPending, mutate, reset } = save;
  const submit = useCallback(
    (input: StudioProfileInput) => {
      if (isPending) {
        return;
      }
      setSaved(false);
      reset();
      const found = checkedErrors(input);
      setErrors(found);
      if (Object.keys(found).length === 0) {
        mutate(input);
      }
    },
    [isPending, mutate, reset],
  );
  const formError =
    save.isError && !isStudioSwitch(save.error) && !FIELD_CODES.has(codeOf(save.error) ?? "")
      ? portfolioFailureMessage(save.error, m.profile_save_failed)
      : undefined;
  return { submit, errors, saved, isPending, formError };
}

export type { ProfileErrors, ProfileSave };
export { useProfileSave };
