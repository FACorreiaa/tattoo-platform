import { fileURLToPath } from "node:url";

import { compile } from "@inlang/paraglide-js";

import { paraglideOptions } from "../paraglide.options.ts";

// Regenerates `src/paraglide` from `messages/*.json`. Runs from `postinstall` and `pnpm i18n:compile`,
// so lint and typecheck work on a clean checkout before any dev or build run. Paths resolve against the app.
process.chdir(fileURLToPath(new URL("..", import.meta.url)));
await compile({ ...paraglideOptions, strategy: [...paraglideOptions.strategy] });
