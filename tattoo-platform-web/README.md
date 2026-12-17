# tattoo-platform-web

Vite+ monorepo (pnpm 12.28.0, driven through `vp`). Read `../AGENTS.md` and `../DESIGN.md` first.

- `apps/web`: the React 19 app (TanStack Router, file-based routes in `src/routes`; primitives in `src/ui`).
- `packages/ui-tokens`: `base.css`, the theme contract as a Tailwind v4 theme, and `themes/*.css`, the themes that fill it (DESIGN.md sections 3 and 13). `node tools/check-contrast.ts` checks every theme in both modes.
- `packages/api-client`: `@tp/api-client`, typed from `tattoo-platform-api/api/openapi.yaml`
  (`vp run @tp/api-client#generate`, or `task gen` from the repo root).

```bash
vp install
vp run dev        # web on :5173; /api proxies to the API on :8080
vp check          # format, lint, types
vp test
vp run ready      # check + test + build
```

No git hooks are installed: the git root is the outer repo, which also holds the Go API, and
`vp config` would set its `core.hooksPath`. CI is the gate; run `vp staged` by hand if you want it.
