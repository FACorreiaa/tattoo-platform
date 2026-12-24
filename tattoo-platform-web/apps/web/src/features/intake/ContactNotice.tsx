import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import { PrivacyText } from "./PrivacyText.tsx";

interface ContactNoticeProps {
  studioName: string;
  privacyText: string | undefined;
}

/** Who receives what the visitor leaves here, and what for; the rest is in the studio's own words, if it wrote any. */
function ContactNotice({ studioName, privacyText }: ContactNoticeProps): ReactElement {
  return (
    <div className="flex flex-wrap items-center gap-4">
      <p className="min-w-0 flex-1 basis-48 text-base">{m.intake_contact_notice({ studio: studioName })}</p>
      {privacyText !== undefined && <PrivacyText text={privacyText} />}
    </div>
  );
}

export { ContactNotice };
