import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { ConsentNotice } from "./ConsentNotice.tsx";

const STUDIO = "Estúdio Tinta Demo";

describe(ConsentNotice, () => {
  afterEach(cleanup);

  it("names the studio, says what it would see and how to stop, and offers both answers", () => {
    expect.assertions(4);

    const accept = vi.fn<() => void>();
    const later = vi.fn<() => void>();
    render(<ConsentNotice studio={STUDIO} onAccept={accept} onLater={later} isPending={false} failed={false} />);

    expect(screen.getByText(m.visitor_notice_title({ studio: STUDIO }))).toBeDefined();
    // The body names the way out by the words on the footer's button.
    expect(screen.getByText(m.visitor_notice_body({ studio: STUDIO })).textContent).toContain(m.visitor_withdraw());

    fireEvent.click(screen.getByRole("button", { name: m.visitor_notice_accept() }));
    fireEvent.click(screen.getByRole("button", { name: m.visitor_notice_later() }));

    expect(accept).toHaveBeenCalledTimes(1);
    expect(later).toHaveBeenCalledTimes(1);
  });

  it("says so in words when the answer could not be saved", () => {
    expect.assertions(1);

    const ignore = vi.fn<() => void>();
    render(<ConsentNotice studio={STUDIO} onAccept={ignore} onLater={ignore} isPending={false} failed />);

    expect(screen.getByText(m.visitor_notice_failed())).toBeDefined();
  });

  it("leaves a spacer as tall as the notice, so the footer can scroll clear of it", () => {
    expect.assertions(2);

    const height = vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(132);
    const ignore = vi.fn<() => void>();
    render(<ConsentNotice studio={STUDIO} onAccept={ignore} onLater={ignore} isPending={false} failed={false} />);

    const spacer = screen.getByTestId("consent-notice-spacer");

    expect(spacer.style.height).toBe("132px");
    expect(spacer.getAttribute("aria-hidden")).toBe("true");

    height.mockRestore();
  });
});
