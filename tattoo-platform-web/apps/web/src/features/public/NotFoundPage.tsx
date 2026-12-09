import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import { MessagePage } from "./MessagePage.tsx";

/** Any path no route matches. The router's own default is an English literal. */
function NotFoundPage(): ReactElement {
  return <MessagePage title={m.not_found_title()} body={m.not_found_body()} />;
}

export { NotFoundPage };
