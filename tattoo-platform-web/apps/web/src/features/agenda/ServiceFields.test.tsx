import { cleanup, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderAsMember } from "@/testing/session.tsx";

import { hintOf } from "./agendaHarness.ts";
import { ServiceFields } from "./ServiceFields.tsx";
import { ServiceForm } from "./ServiceForm.tsx";

function nothing(): void {
  // The form is neither saved nor cancelled here.
}

function NewService(): ReactElement {
  return <ServiceForm onDone={nothing} onCancel={nothing} />;
}

describe(ServiceFields, () => {
  afterEach(cleanup);

  it("ties each hint to its field", async () => {
    expect.assertions(2);

    renderAsMember("owner", NewService, "/app/services");
    const duration = await screen.findByLabelText(m.services_duration_label());
    const online = screen.getByRole("checkbox", { name: m.services_online_label() });

    expect(hintOf(duration)).toBe(m.services_duration_hint());
    expect(hintOf(online)).toBe(m.services_online_hint());
  });
});
