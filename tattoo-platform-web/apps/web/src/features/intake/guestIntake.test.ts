import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { onceThen } from "@/testing/stubApi.ts";

import {
  bodies,
  INTAKE,
  keepDraft,
  next,
  on,
  openAt,
  PATH,
  press,
  refuse,
  rules,
  settle,
  STUDIO_NAME,
  SUBMIT,
} from "./intakeHarness.ts";

// The form for one of the guest artists the studio announced, who is in the address.

const RITA = { id: "7b2f3a52-6d5e-4a80-9d0f-0d1f7a2f0009", name: "Rita Ink" };
const FOR_RITA = `${PATH}?artist=${RITA.id}`;
const WITH_RITA = rules({ guests: [RITA] });

/** The rules as an API from before guests had them. */
async function withoutList(request: Request): Promise<Response> {
  const answer = await rules()(request);
  const text = await answer.text();
  return new Response(text.replace('"guests":[]', '"older":true'), { headers: { "Content-Type": "application/json" } });
}

describe("an intake for a guest artist", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("says who it is for on every step, and sends it to them", async () => {
    expect.assertions(3);

    keepDraft();
    const { seen } = openAt(`${FOR_RITA}#contact`, { [INTAKE]: WITH_RITA });
    await on(m.intake_step_contact());

    expect(screen.getByText(`${STUDIO_NAME} · Rita Ink`)).toBeDefined();

    next();
    await on(m.intake_step_summary());

    expect(screen.getByText(`${STUDIO_NAME} · Rita Ink`)).toBeDefined();

    press(m.intake_submit());
    await on(m.intake_sent_title());

    expect(bodies(seen, SUBMIT)).toMatchObject([{ artistId: RITA.id }]);
  });

  it.each([
    ["someone who is not a guest there", `${PATH}?artist=x`, WITH_RITA],
    ["nobody", PATH, WITH_RITA],
    ["a guest, to an API that does not list them yet", FOR_RITA, withoutList],
  ])("goes to the studio with %s in the address", async (_who, path, answer) => {
    expect.assertions(2);

    keepDraft();
    const { seen } = openAt(`${path}#summary`, { [INTAKE]: answer });
    await on(m.intake_step_summary());

    expect(screen.queryByText(`${STUDIO_NAME} · Rita Ink`)).toBeNull();

    press(m.intake_submit());
    await on(m.intake_sent_title());

    expect(bodies(seen, SUBMIT)[0]).not.toHaveProperty("artistId");
  });

  it("says that the guest is gone when they left meanwhile, and the next send goes to the studio", async () => {
    expect.assertions(3);

    keepDraft();
    let answer = WITH_RITA;
    const { seen } = openAt(`${FOR_RITA}#summary`, {
      [INTAKE]: (request) => answer(request),
      [SUBMIT]: onceThen(refuse(422, "invalid_artist"), () => Response.json({ replyDays: 2 }, { status: 201 })),
    });
    await on(m.intake_step_summary());
    answer = rules();
    press(m.intake_submit());

    await expect(screen.findByText(m.intake_guest_gone())).resolves.toBeDefined();

    await settle();

    expect(screen.queryByText(`${STUDIO_NAME} · Rita Ink`)).toBeNull();

    press(m.intake_submit());
    await on(m.intake_sent_title());

    expect(bodies(seen, SUBMIT)[1]).not.toHaveProperty("artistId");
  });
});
