import { cleanup, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { formatSpotDates } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";
import { januaryDay, restoreHostZone, setHostZone } from "@/testing/hostZone.ts";
import { renderRoutes } from "@/testing/renderRoutes.tsx";

import type { Summary } from "./spotFixtures.ts";
import { CANCELLED, DEMO, ENDED, INVITED, OPENS_AT, UPCOMING } from "./spotFixtures.ts";
import { SpotStatus } from "./SpotStatus.tsx";

// 5 January in the active locale, as a reader of the page sees it.
const OPENS_ON = new Intl.DateTimeFormat(getLocale(), { day: "numeric", month: "long" }).format(new Date(OPENS_AT));

function show(spot: Summary | undefined): void {
  function Page(): ReactElement {
    return <SpotStatus studioName={DEMO.name} spot={spot} />;
  }
  renderRoutes({ "/app": Page }, "/app");
}

describe(SpotStatus, () => {
  afterEach(cleanup);

  it("offers an invitation's guest Aceitar, with the studio and the spot's days", async () => {
    expect.assertions(3);

    show(INVITED);
    const status = await screen.findByRole("region", { name: DEMO.name });

    expect(status.textContent).toContain(formatSpotDates(INVITED));
    expect(screen.getByRole("heading", { level: 1, name: DEMO.name })).toBeDefined();
    expect(screen.getByRole("button", { name: m.spot_accept() })).toBeDefined();
  });

  it("says when a confirmed spot's access opens, from the API's own date", async () => {
    expect.assertions(2);

    show(UPCOMING);

    await expect(screen.findByText(m.spot_opens({ date: OPENS_ON }))).resolves.toBeDefined();
    expect(screen.queryByRole("button", { name: m.spot_accept() })).toBeNull();
  });

  it.each([
    ["ended", ENDED],
    ["invited, its window closed,", { ...INVITED, access: "ended" } satisfies Summary],
  ])("says an %s spot has ended, with nothing to accept", async (_name, spot) => {
    expect.assertions(3);

    show(spot);

    await expect(screen.findByText(m.spot_ended())).resolves.toBeDefined();
    expect(screen.queryByText(m.spot_cancelled())).toBeNull();
    expect(screen.queryByRole("button", { name: m.spot_accept() })).toBeNull();
  });

  it("says a cancelled spot was cancelled, not that it ended", async () => {
    expect.assertions(3);

    show(CANCELLED);

    await expect(screen.findByText(m.spot_cancelled())).resolves.toBeDefined();
    expect(screen.queryByText(m.spot_ended())).toBeNull();
    expect(screen.queryByRole("button", { name: m.spot_accept() })).toBeNull();
  });

  it("tells a guest with no spot at all that they have no access now", async () => {
    expect.assertions(1);

    show(undefined);

    await expect(screen.findByText(m.guest_spot_inactive())).resolves.toBeDefined();
  });

  describe("in the studio's time zone", () => {
    // A guest in Lisbon at a Madrid studio: one hour behind it.
    beforeEach(() => {
      setHostZone("Europe/Lisbon");
    });

    afterEach(restoreHostZone);

    it("says access opens on the studio's day, not the viewer's", async () => {
      expect.assertions(1);

      // 00:00 in Madrid on 6 January is still 23:00 on 5 January in Lisbon.
      show({ ...UPCOMING, accessOpensAt: "2027-01-05T23:00:00Z", timeZone: "Europe/Madrid" });
      const opens = m.spot_opens({ date: januaryDay(6) });

      await expect(screen.findByText(opens)).resolves.toBeDefined();
    });
  });
});
