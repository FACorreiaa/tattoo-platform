import type { ReactElement, ReactNode } from "react";

import { Preferences } from "@/features/theme/Preferences.tsx";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { CenteredPage } from "@/ui/CenteredPage.tsx";
import { PAGE_TITLE } from "@/ui/typography.ts";

/** A page that only says something: a title, one sentence, and maybe an action. */
function MessagePage({ title, body, children }: { title: string; body: string; children?: ReactNode }): ReactElement {
  useDocumentTitle(title);
  return (
    <CenteredPage corner={Preferences}>
      <div className="flex flex-col gap-4">
        <h1 className={`${PAGE_TITLE} wrap-anywhere`}>{title}</h1>
        <p className="text-base text-muted-foreground">{body}</p>
      </div>
      {children}
    </CenteredPage>
  );
}

export { MessagePage };
