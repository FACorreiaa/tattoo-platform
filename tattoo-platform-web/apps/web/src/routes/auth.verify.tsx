import { createFileRoute } from "@tanstack/react-router";

import { VerifyPage } from "@/features/auth/VerifyPage.tsx";

export const Route = createFileRoute("/auth/verify")({ component: VerifyPage });
