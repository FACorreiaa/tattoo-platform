import { createFileRoute, redirect } from "@tanstack/react-router";

// No landing page in Phase 0. `/login` sends a signed-in person on to `/app` once they sign in.
export const Route = createFileRoute("/")({
  beforeLoad: () => {
    // TanStack Router's redirect is thrown by design.
    // oxlint-disable-next-line typescript/only-throw-error
    throw redirect({ to: "/login" });
  },
});
