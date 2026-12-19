import type { components } from "@tp/api-client";
import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

type StudioLink = components["schemas"]["StudioLink"];

interface ShownLink {
  href: string;
  /** What the visitor reads: a handle, a host, an address. */
  text: string;
  /** Said before the text to a screen reader, where the text alone does not name the network. */
  network?: string;
}

/** The host of an `https://` address, as people say it (`www.tinta.pt`); the address itself if it does not parse. */
function hostOf(address: string): string {
  try {
    return new URL(address).host;
  } catch {
    return address;
  }
}

function shown(link: StudioLink): ShownLink {
  switch (link.kind) {
    case "instagram": {
      return {
        href: `https://www.instagram.com/${link.value}`,
        text: `@${link.value}`,
        network: m.studio_link_instagram(),
      };
    }
    case "tiktok": {
      return { href: `https://www.tiktok.com/@${link.value}`, text: `@${link.value}`, network: m.studio_link_tiktok() };
    }
    case "website": {
      return { href: link.value, text: hostOf(link.value) };
    }
    case "email": {
      return { href: `mailto:${link.value}`, text: link.value };
    }
    default: {
      return { href: link.value, text: link.value };
    }
  }
}

/**
 * The studio's links as text links in the ink (DESIGN.md section 1): Instagram and TikTok as `@handle`,
 * a website as its host, an email as the address. Each stands on its own 44 px line, not inside prose.
 */
function StudioLinks({ links }: { links: StudioLink[] }): ReactElement | undefined {
  if (links.length === 0) {
    return undefined;
  }
  return (
    <ul aria-label={m.studio_links_label()} className="flex flex-wrap gap-x-6">
      {links.map((link) => {
        const { href, text, network } = shown(link);
        return (
          <li key={`${link.kind}:${link.value}`}>
            <a
              href={href}
              className="inline-flex min-h-11 items-center text-base text-primary-text underline decoration-1 underline-offset-4"
            >
              {network !== undefined && <span className="sr-only">{`${network} `}</span>}
              {text}
            </a>
          </li>
        );
      })}
    </ul>
  );
}

export { StudioLinks };
