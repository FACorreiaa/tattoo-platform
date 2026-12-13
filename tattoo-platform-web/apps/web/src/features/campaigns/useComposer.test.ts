import { describe, expect, it } from "vite-plus/test";

import { linkApplies } from "./useComposer.ts";

describe(linkApplies, () => {
  it("asks for a link on a new post, and wherever an email's subject or body uses {link}", () => {
    expect.assertions(5);

    expect(linkApplies({ kind: "new_post", channel: "whatsapp" }, { subject: "", body: "Olá" })).toBe(true);
    expect(linkApplies({ kind: "promo", channel: "email" }, { subject: "", body: "Vê {link}" })).toBe(true);
    expect(linkApplies({ kind: "promo", channel: "email" }, { subject: "Vê {link}", body: "Olá" })).toBe(true);
    // WhatsApp has no subject: the API never sees it, so a leftover {link} there asks for nothing.
    expect(linkApplies({ kind: "promo", channel: "whatsapp" }, { subject: "Vê {link}", body: "Olá" })).toBe(false);
    expect(linkApplies({ kind: "promo", channel: "email" }, { subject: "Olá", body: "Olá" })).toBe(false);
  });
});
