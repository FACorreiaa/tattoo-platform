import type { ReactElement, ReactNode } from "react";

import { LocaleSwitcher } from "@/features/i18n/LocaleSwitcher.tsx";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { CenteredPage } from "@/ui/CenteredPage.tsx";
import { PAGE_TITLE } from "@/ui/typography.ts";

/** A page that only says something: a title, one sentence, and maybe an action. */
function MessagePage({ title, body, children }: { title: string; body: string; children?: ReactNode }): ReactElement {
  useDocumentTitle(title);
  return (
    <CenteredPage corner={LocaleSwitcher}>
      <div className="flex flex-col gap-4">
        <h1 className={PAGE_TITLE}>{title}</h1>
        <p className="text-base text-muted-foreground">{body}</p>
      </div>
      {children}
    </CenteredPage>
  );
}

export { MessagePage };
