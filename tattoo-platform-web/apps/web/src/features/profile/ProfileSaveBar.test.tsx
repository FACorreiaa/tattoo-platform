import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { ProfileSaveBar } from "./ProfileSaveBar.tsx";
import type { ProfileSave } from "./useProfileSave.ts";

const SAVE: ProfileSave = {
  submit: vi.fn<ProfileSave["submit"]>(),
  errors: {},
  saved: false,
  isPending: false,
  formError: undefined,
};
const onSave = vi.fn<() => void>();

describe(ProfileSaveBar, () => {
  afterEach(cleanup);

  // Only an image still on its way blocks the profile's save (`profileImages.ts`, `blocks`); a failed one
  // does not, so the hint must not tell the owner to remove failed images.
  it("asks only to wait while a new image is on its way", () => {
    expect.assertions(3);

    render(<ProfileSaveBar save={SAVE} imagesPending onSave={onSave} />);

    expect(screen.getByRole("button", { name: m.profile_save() }).hasAttribute("disabled")).toBe(true);
    expect(screen.getByText(m.profile_images_wait())).toBeDefined();
    expect(screen.queryByText(m.media_wait_or_remove())).toBeNull();
  });

  it("says nothing about images when none is on its way", () => {
    expect.assertions(2);

    render(<ProfileSaveBar save={SAVE} imagesPending={false} onSave={onSave} />);

    expect(screen.getByRole("button", { name: m.profile_save() }).hasAttribute("disabled")).toBe(false);
    expect(screen.queryByText(m.profile_images_wait())).toBeNull();
  });
});
