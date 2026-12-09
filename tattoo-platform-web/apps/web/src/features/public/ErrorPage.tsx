import { useRouter } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import { MessagePage } from "./MessagePage.tsx";

/** A route's loader failed (the API is unreachable, say). Retrying reruns it. */
function ErrorPage(): ReactElement {
  const router = useRouter();
  const retry = useCallback(() => {
    void router.invalidate();
  }, [router]);
  return (
    <MessagePage title={m.page_failed_title()} body={m.page_failed_body()}>
      <div>
        <Button variant="primary" onPress={retry}>
          {m.common_retry()}
        </Button>
      </div>
    </MessagePage>
  );
}

export { ErrorPage };
