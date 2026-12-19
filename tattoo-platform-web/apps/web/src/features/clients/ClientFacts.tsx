import { Link } from "@tanstack/react-router";
import type { ReactElement, ReactNode } from "react";
import { useMemo } from "react";

import { ENDONYMS } from "@/features/i18n/locale.ts";
import { TierBadge } from "@/features/vip/TierBadge.tsx";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import type { ClientDetail, ClientRef } from "./clientQueries.ts";
import { atHandle, SOURCE_LABELS } from "./clientQueries.ts";

const TEXT_LINK =
  "inline-flex min-h-11 items-center font-medium text-primary-text underline-offset-4 transition-colors duration-fast ease-out hover:underline";

/** Back to the list, as a text link in `primary-text`, 44 px tall. */
function BackLink(): ReactElement {
  return (
    <Link to="/app/clients" className={TEXT_LINK}>
      {m.clients_back()}
    </Link>
  );
}

/** The client's name as the page title, with the tier badge beside it when the client has one. */
function ClientTitle({ client }: { client: ClientDetail }): ReactElement {
  return (
    <div className="flex flex-wrap items-center gap-3">
      <h1 className={CONSOLE_TITLE}>{client.name}</h1>
      <TierBadge tier={client.tier} />
    </div>
  );
}

/** One fact: the label in `muted-foreground`, the value in `foreground`, or "not set" in `subtle-foreground`. */
function Fact({ label, children }: { label: string; children: ReactNode }): ReactElement {
  return (
    <div className="flex flex-col gap-1 py-3 sm:grid sm:grid-cols-3 sm:gap-6">
      <dt className="text-sm font-medium text-muted-foreground">{label}</dt>
      <dd className="text-base break-all text-foreground sm:col-span-2">
        {children ?? <span className="text-subtle-foreground">{m.client_unset()}</span>}
      </dd>
    </div>
  );
}

function ReferrerLink({ referrer }: { referrer: ClientRef }): ReactElement {
  const params = useMemo(() => ({ clientId: referrer.id }), [referrer.id]);
  return (
    <Link to="/app/clients/$clientId" params={params} className={TEXT_LINK}>
      {referrer.name}
    </Link>
  );
}

/** Contact, language, source and referrer, as a definition list; what is not known says so. */
function Facts({ client }: { client: ClientDetail }): ReactElement {
  return (
    <dl className="divide-y divide-border border-y border-border">
      <Fact label={m.client_email_label()}>{client.email}</Fact>
      <Fact label={m.client_phone_label()}>{client.phone}</Fact>
      <Fact label={m.client_instagram_label()}>
        {client.instagramHandle === undefined ? undefined : atHandle(client.instagramHandle)}
      </Fact>
      <Fact label={m.client_locale_label()}>{client.locale === undefined ? undefined : ENDONYMS[client.locale]}</Fact>
      <Fact label={m.client_source_label()}>
        {client.source === undefined ? undefined : SOURCE_LABELS[client.source]()}
      </Fact>
      <Fact label={m.client_referrer_label()}>
        {client.referredBy === undefined ? undefined : <ReferrerLink referrer={client.referredBy} />}
      </Fact>
    </dl>
  );
}

export { BackLink, ClientTitle, Facts };
