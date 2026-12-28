import { screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { LEONOR, ONLINE, RUI, STUDIO_NAME } from "./bookingFixtures.ts";
import {
  BOOKING,
  bodies,
  choose,
  fill,
  offer,
  openForm,
  press,
  reads,
  settle,
  setUp,
  SLOTS_READ,
  tearDown,
  title,
} from "./bookingHarness.ts";
import { PickService } from "./PickService.tsx";

// The form for an artist who was chosen before the service, on the studio's page.

const BOTH = { [BOOKING]: offer({ artists: [LEONOR, RUI] }) };

describe(PickService, () => {
  beforeEach(setUp);

  afterEach(tearDown);

  it("asks what they want from the artist first, of what can be booked online", async () => {
    expect.assertions(4);

    const seen = await openForm(BOTH, `?service=none&artist=${RUI.id}`);

    expect(title()).toBe(m.book_with({ artist: "Rui Pena" }));
    expect(screen.getAllByRole("link").map((link) => [link.textContent, link.getAttribute("href")])).toStrictEqual([
      [ONLINE.name, `/demo/book?service=${ONLINE.id}&artist=${RUI.id}`],
      [m.post_back({ studio: STUDIO_NAME }), "/demo"],
    ]);
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(reads(seen)).toStrictEqual([]);
  });

  it("opens the form with the artist chosen and their times, and sends it to them", async () => {
    expect.assertions(3);

    const seen = await openForm(BOTH, `?artist=${RUI.id}`);

    expect(screen.getByRole("radio", { name: "Rui Pena" }).getAttribute("aria-checked")).toBe("true");
    expect(seen.find(({ key }) => key === SLOTS_READ)?.query).toContain(RUI.id);

    fill();
    await press(m.book_submit());

    expect(bodies(seen)).toMatchObject([{ artistId: RUI.id }]);
  });

  it("still lets them choose another artist", async () => {
    expect.assertions(1);

    const seen = await openForm(BOTH, `?artist=${RUI.id}`);
    choose(m.book_artist_label(), "Leonor Vaz");
    await settle();
    fill();
    await press(m.book_submit());

    expect(bodies(seen)).toMatchObject([{ artistId: LEONOR.id }]);
  });

  it.each([
    ["the day they arrive", "2027-02-20", "2027-02-20"],
    ["today, once they are here", "2027-01-02", "2027-01-04"],
  ])("reads the times of a guest artist from %s", async (_when, from, first) => {
    expect.assertions(1);

    const guest = { ...RUI, from, to: "2027-02-27" };
    const seen = await openForm({ [BOOKING]: offer({ artists: [LEONOR, guest] }) }, `?artist=${RUI.id}`);

    expect(reads(seen)).toStrictEqual([first]);
  });

  it("says that the service is gone when neither it nor the artist is there", async () => {
    expect.assertions(1);

    await openForm(BOTH, "?service=none&artist=x");

    expect(title()).toBe(m.book_service_gone_title());
  });
});
