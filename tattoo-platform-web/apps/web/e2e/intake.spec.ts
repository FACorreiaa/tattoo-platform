import type { APIRequestContext, Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { seriousViolations } from "./axe.ts";
import { landscapeJpeg, signedInStudio } from "./fixtures/images.ts";
import { reseed } from "./global-setup.ts";
import { clientIdByName, contextOptions, copy, signIn } from "./support.ts";

// The public intake form (Phase 2b), on a phone, against the seeded demo studio: no fingers, and a minimum
// of 60 €. The reseed before each test empties the studio's inbox and puts those rules back. The API stores
// five submits an hour from one address, and takes thirty, so only two of these tests send anything.
const say = copy("pt-PT");
const FORM = "/demo/intake";
const STUDIO_NAME = "Estúdio Tinta Demo";
const CLIENT = { name: "Marta Costa", firstName: "Marta" };
const IDEA = "Uma andorinha em voo, linha fina.\nCom espaço para outra mais tarde.";
const IMAGE_HUES = [20, 200] as const;

test.beforeEach(reseed);
// The specs after this one start from the seed too, with the hour's sign-in links back.
test.afterAll(reseed);

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

/** The signed-in studio's leads, from `GET /intakes`. */
async function leads(request: APIRequestContext): Promise<Record<string, unknown>[]> {
  const response = await request.get("/api/intakes");
  const body: unknown = await response.json();
  if (!response.ok() || !isRecord(body) || !Array.isArray(body["items"])) {
    throw new TypeError(`GET /intakes answered ${response.status()}`);
  }
  return body["items"].filter((item) => isRecord(item));
}

/** One lead in full, from `GET /intakes/{id}`. */
async function lead(request: APIRequestContext, id: unknown): Promise<unknown> {
  const response = await request.get(`/api/intakes/${String(id)}`);
  return response.json();
}

function heading(page: Page, key: string, values?: Readonly<Record<string, string>>): ReturnType<Page["getByRole"]> {
  return page.getByRole("heading", { level: 1, name: say(key, values) });
}

async function choose(page: Page, group: string, option: string): Promise<void> {
  await page
    .getByRole("radiogroup", { name: say(group) })
    .getByRole("radio", { name: say(option), exact: true })
    .click();
}

async function goOn(page: Page): Promise<void> {
  await page.getByRole("button", { name: say("intake_next") }).click();
}

/** The first step, for a visitor with no style in mind. */
async function passStyle(page: Page): Promise<void> {
  await expect(heading(page, "intake_step_style")).toBeVisible();
  await page.getByRole("button", { name: say("intake_style_unsure") }).click();
}

async function pickStyle(page: Page, name: string): Promise<void> {
  await expect(heading(page, "intake_step_style")).toBeVisible();
  await page.getByRole("radio", { name, exact: true }).click();
}

async function fillIdea(page: Page): Promise<void> {
  await expect(heading(page, "intake_step_idea")).toBeVisible();
  await choose(page, "intake_source_label", "intake_source_instagram");
  await choose(page, "intake_cover_label", "intake_no");
  await page.getByLabel(say("intake_idea_label")).fill(IDEA);
}

async function fillPlacement(page: Page, zone = "forearm"): Promise<void> {
  await expect(heading(page, "intake_step_placement")).toBeVisible();
  await choose(page, "intake_view_label", "intake_view_front");
  await page.getByLabel(say("intake_zone_label")).selectOption(zone);
  await choose(page, "intake_side_label", "intake_side_left");
}

async function fillSize(page: Page): Promise<void> {
  await expect(heading(page, "intake_step_size")).toBeVisible();
  await page.getByLabel(say("intake_width_label")).fill("12,5");
  await page.getByLabel(say("intake_height_label")).fill("6");
  await page.getByRole("checkbox").click();
  await page
    .getByRole("radiogroup", { name: say("intake_budget_label") })
    .getByRole("radio", { name: /150/u })
    .click();
}

/** The first four steps, up to the contact. */
async function fillToContact(page: Page): Promise<void> {
  await passStyle(page);
  await fillIdea(page);
  await goOn(page);
  await fillPlacement(page);
  await goOn(page);
  await fillSize(page);
  await goOn(page);
}

test("a visitor fills every step with two images, sends it once from two tabs, and the owner has the lead", async ({
  browser,
  page,
}, testInfo) => {
  const phone = await browser.newContext(contextOptions(testInfo.project.use));
  try {
    const visitor = await phone.newPage();
    await visitor.goto("/demo");
    await visitor.getByRole("link", { name: say("intake_ask") }).click();
    await pickStyle(visitor, "Fineline");
    await visitor.getByRole("button", { name: say("intake_style_confirm") }).click();
    await fillIdea(visitor);
    const [first, second] = IMAGE_HUES;
    await visitor.getByLabel(say("intake_refs_add")).setInputFiles([
      { name: "a.jpg", mimeType: "image/jpeg", buffer: await landscapeJpeg(visitor, first, "A") },
      { name: "b.jpg", mimeType: "image/jpeg", buffer: await landscapeJpeg(visitor, second, "B") },
    ]);
    await expect(visitor.getByText(say("intake_refs_sent"))).toHaveCount(IMAGE_HUES.length);
    await goOn(visitor);
    await fillPlacement(visitor);
    await goOn(visitor);
    await fillSize(visitor);
    await goOn(visitor);
    await expect(heading(visitor, "intake_step_contact")).toBeVisible();
    await visitor.getByLabel(say("intake_name_label")).fill("Rita Visitante");
    await visitor.getByLabel(say("intake_phone_label")).fill("912 345 398");
    await goOn(visitor);
    await expect(heading(visitor, "intake_step_summary")).toBeVisible();
    await expect(visitor.getByText("12,5 × 6 cm")).toBeVisible();
    // Without its code it is a number of the studio's country.
    await expect(visitor.getByText("+351 912 345 398")).toBeVisible();
    const otherTab = await phone.newPage();
    await otherTab.goto(`${FORM}#summary`);
    await expect(heading(otherTab, "intake_step_summary")).toBeVisible();
    await visitor.getByRole("button", { name: say("intake_submit") }).click();
    await expect(heading(visitor, "intake_sent_title")).toBeVisible();
    await expect(visitor.getByText("12,5 × 6 cm")).toBeVisible();
    // The other tab has the same request, and cannot send it again.
    await expect(heading(otherTab, "intake_sent_title")).toBeVisible();
    await expect(otherTab.getByText(say("intake_sent_already", { studio: STUDIO_NAME }))).toBeVisible();
    await otherTab.close();
    // A reload still says that it was sent, and no longer what was in it.
    await visitor.reload();
    await expect(heading(visitor, "intake_sent_title")).toBeVisible();
    await expect(visitor.getByText(say("intake_sent_body", { studio: STUDIO_NAME }))).toBeVisible();
    await expect(visitor.getByText("12,5 × 6 cm")).toHaveCount(0);
    // Sent: back leaves the form, and does not open its steps again.
    await visitor.goBack();
    await visitor.waitForURL("**/demo");
  } finally {
    await phone.close();
  }

  await signIn(page, say);
  await page.waitForURL("**/app");
  const [sent, ...others] = await leads(page.request);
  expect(others).toStrictEqual([]);
  expect(await lead(page.request, sent?.["id"])).toMatchObject({
    name: "Rita Visitante",
    phone: "+351912345398",
    styleName: "Fineline",
    idea: IDEA,
    placement: { view: "front", zone: "forearm", side: "left" },
    widthCm: 12.5,
    heightCm: 6,
    budgetMaxCents: 15_000,
    references: [{}, {}],
  });
});

test("a reload keeps the step and its answers", async ({ page }) => {
  await page.goto(FORM);
  await passStyle(page);
  await fillIdea(page);
  await goOn(page);
  await fillPlacement(page);
  await goOn(page);
  await fillSize(page);
  await page.reload();
  await expect(heading(page, "intake_step_size")).toBeVisible();
  await expect(page.getByLabel(say("intake_width_label"))).toHaveValue("12,5");
  await expect(page.getByRole("checkbox")).toBeChecked();
  await page.getByRole("button", { name: say("intake_back") }).click();
  await expect(heading(page, "intake_step_placement")).toBeInViewport({ ratio: 1 });
  await expect(page.getByLabel(say("intake_zone_label"))).toHaveValue("forearm");
  // "Voltar" is the browser's back, so the browser's own goes on from there, to the step before.
  await page.goBack();
  await expect(heading(page, "intake_step_idea")).toBeVisible();
});

test("a zone the studio does not tattoo ends at its step, politely", async ({ page }) => {
  await page.goto(FORM);
  await passStyle(page);
  await fillIdea(page);
  await goOn(page);
  await fillPlacement(page, "fingers");
  await goOn(page);
  await expect(heading(page, "intake_declined_title", { studio: STUDIO_NAME })).toBeVisible();
  const zone = say("intake_zone_fingers");
  await expect(page.getByText(say("intake_declined_placement", { zone }))).toBeVisible();
  expect(await seriousViolations(page), "axe on the decline screen").toStrictEqual([]);
  await page.getByRole("link", { name: say("post_back", { studio: STUDIO_NAME }) }).click();
  await page.waitForURL("**/demo");
});

test("a client on their personal link is greeted, gives no contact, and the lead is theirs", async ({
  browser,
  page,
}, testInfo) => {
  await signIn(page, say);
  await page.waitForURL("**/app");
  const studio = await signedInStudio(page.request);
  const clientId = await clientIdByName(page.request, CLIENT.name);
  const answer = await page.request.post(`/api/clients/${clientId}/link`, { headers: studio.headers });
  const minted: unknown = await answer.json();
  const link = isRecord(minted) ? String(minted["url"]) : "";

  const phone = await browser.newContext(contextOptions(testInfo.project.use));
  try {
    const visitor = await phone.newPage();
    await visitor.goto(new URL(link).pathname);
    await visitor.waitForURL("**/demo");
    await visitor.goto(FORM);
    await fillToContact(visitor);
    await expect(heading(visitor, "intake_known_hello", { name: CLIENT.firstName })).toBeVisible();
    await expect(visitor.getByLabel(say("intake_name_label"))).toHaveCount(0);
    await expect(visitor.getByLabel(say("intake_phone_label"))).toHaveCount(0);
    expect(await seriousViolations(visitor), "axe on a known client's contact step").toStrictEqual([]);
    await goOn(visitor);
    await visitor.getByRole("button", { name: say("intake_submit") }).click();
    await expect(heading(visitor, "intake_sent_title")).toBeVisible();
    expect(await seriousViolations(visitor), "axe on the confirmation").toStrictEqual([]);
  } finally {
    await phone.close();
  }
  const [sent] = await leads(page.request);
  expect(await lead(page.request, sent?.["id"])).toMatchObject({ client: { id: clientId } });
});

test("a refused send shows why, on the screen the visitor is looking at", async ({ page }) => {
  // Refused here, not by the API: a refusal of its own would count towards the hour's attempts.
  let answer = { status: 429, code: "too_many_intakes" };
  await page.route("**/api/public/studios/demo/intakes", (route) =>
    route.fulfill({ status: answer.status, json: { code: answer.code, message: "x" } }),
  );
  await page.route("**/api/public/studios/demo/visitor", (route) =>
    route.fulfill({ json: { known: true, firstName: CLIENT.firstName, consent: "granted" } }),
  );
  await page.goto(FORM);
  await fillToContact(page);
  await expect(heading(page, "intake_known_hello", { name: CLIENT.firstName })).toBeVisible();
  await goOn(page);
  await expect(heading(page, "intake_step_summary")).toBeVisible();
  await page.getByRole("button", { name: say("intake_submit") }).click();
  const refused = page.getByRole("alert").filter({ hasText: say("intake_error_too_many") });
  await expect(refused).toBeInViewport({ ratio: 1 });
  expect(await seriousViolations(page), "axe on a refused summary").toStrictEqual([]);

  // A refusal that belongs to another step is in view there too.
  answer = { status: 422, code: "contact_required" };
  await page.getByRole("button", { name: say("intake_submit") }).click();
  await expect(heading(page, "intake_step_contact")).toBeVisible();
  const gone = page.getByRole("alert").filter({ hasText: say("intake_known_gone") });
  await expect(gone).toBeInViewport({ ratio: 1 });
});

test("every step passes axe in light and dark", async ({ page }) => {
  await page.goto(FORM);
  await expect(heading(page, "intake_step_style")).toBeVisible();
  expect(await seriousViolations(page), "axe on the styles").toStrictEqual([]);
  await passStyle(page);
  await expect(heading(page, "intake_step_idea")).toBeVisible();
  // With its errors showing: the most there is on a step.
  await goOn(page);
  await expect(page.getByText(say("intake_idea_error"))).toBeVisible();
  expect(await seriousViolations(page), "axe on the idea").toStrictEqual([]);
  await fillIdea(page);
  await goOn(page);
  await fillPlacement(page);
  expect(await seriousViolations(page), "axe on the placement").toStrictEqual([]);
  await goOn(page);
  await fillSize(page);
  expect(await seriousViolations(page), "axe on the size and budget").toStrictEqual([]);
  await goOn(page);
  await expect(heading(page, "intake_step_contact")).toBeVisible();
  await goOn(page);
  await expect(page.getByText(say("intake_name_error"))).toBeVisible();
  expect(await seriousViolations(page), "axe on the contact").toStrictEqual([]);
  await page.getByLabel(say("intake_name_label")).fill("Rita Visitante");
  await page.getByLabel(say("intake_instagram_label")).fill("rita.visitante");
  await goOn(page);
  await expect(heading(page, "intake_step_summary")).toBeVisible();
  expect(await seriousViolations(page), "axe on the summary").toStrictEqual([]);
});
