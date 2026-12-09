import type { ReactElement } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import { useSignOut } from "./useSignOut.ts";

function SignOutButton({ className = "" }: { className?: string }): ReactElement {
  const { mutate, isPending } = useSignOut();
  const signOut = useCallback(() => {
    mutate();
  }, [mutate]);
  return (
    <Button variant="ghost" isPending={isPending} onPress={signOut} className={className}>
      {m.session_sign_out()}
    </Button>
  );
}

export { SignOutButton };
