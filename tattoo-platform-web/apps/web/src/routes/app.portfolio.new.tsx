import { createFileRoute } from "@tanstack/react-router";

import { NewPostPage } from "@/features/portfolio/NewPostPage.tsx";

export const Route = createFileRoute("/app/portfolio/new")({ component: NewPostPage });
