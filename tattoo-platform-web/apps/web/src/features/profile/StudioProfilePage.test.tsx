import { cleanup, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { ActiveSessionContext } from "@/features/session/activeSession.ts";
import type { MemberRole } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { sessionAs } from "@/testing/session.tsx";
import { pause, stubApi } from "@/testing/stubApi.ts";

import { StudioProfilePage } from "./StudioProfilePage.tsx";

const SETTLE_MS = 20;

describe(StudioProfilePage, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it.each<MemberRole>(["artist", "assistant", "guest"])(
    "tells a member who is not the owner (%s) whose page it is, without the intake rules or a request",
    async (role) => {
      expect.assertions(3);

      const seen = stubApi({});
      const session = sessionAs(role);
      function Page(): ReactElement {
        return (
          <ActiveSessionContext value={session}>
            <StudioProfilePage />
          </ActiveSessionContext>
        );
      }
      renderRoutes({ "/app/studio": Page }, "/app/studio");
      const title = await screen.findByRole("heading", { level: 1 });
      await pause(SETTLE_MS);

      expect(title.textContent).toBe(m.profile_owner_only_title());
      expect(screen.queryByRole("button", { name: m.rules_save() })).toBeNull();
      expect(seen).toStrictEqual([]);
    },
  );
});
