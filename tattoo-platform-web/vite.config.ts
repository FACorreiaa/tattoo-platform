import { defineConfig } from "vite-plus";

// Paraglide output is regenerated from messages/*.json; i18n-plugins holds the vendored inlang
// message-format plugin (MIT, minified upstream build).
const generated = ["**/dist/**", "**/*.gen.*", "**/routeTree.gen.ts", "**/paraglide/**", "**/i18n-plugins/**"];
// Vite+ manages its block in these; tattoo-platform-web/AGENTS.md says not to edit it.
const agentDocs = ["AGENTS.md", "CLAUDE.md", "GEMINI.md"];
const testFiles = ["**/*.test.{ts,tsx}"];
const REACT_ARIA = "React Aria is replaced by shadcn/ui (Radix): use the components in @/ui or @/components/ui.";
const VENDORED_ONLY = "Import Radix and cmdk only in src/components/ui; elsewhere use @/ui or @/components/ui.";

export default defineConfig({
  // Not wired to a git hook: the git root is the outer repo, which also holds the Go API, and
  // `vp config` would point its `core.hooksPath` here. Run `vp staged` by hand; CI is the gate.
  staged: {
    "*": "vp check --fix",
  },
  fmt: {
    printWidth: 120,
    ignorePatterns: [...generated, ...agentDocs],
    sortImports: true,
    sortTailwindcss: { stylesheet: "apps/web/src/styles/app.css", functions: ["cn", "cva", "clsx"] },
  },
  lint: {
    jsPlugins: [{ name: "vite-plus", specifier: "vite-plus/oxlint-plugin" }],
    // Every plugin that applies to this stack and every stable category at error. Nursery rules
    // are unstable upstream and stay off. A rule below is off or tuned only when it contradicts
    // another enabled rule or the formatter, does not apply to TypeScript / React 19 / ES2023, or
    // cannot be satisfied with third-party types. Each says which.
    plugins: [
      "eslint",
      "typescript",
      "unicorn",
      "oxc",
      "import",
      "react",
      "react-perf",
      "jsx-a11y",
      "promise",
      "jsdoc",
    ],
    categories: {
      correctness: "error",
      suspicious: "error",
      pedantic: "error",
      perf: "error",
      style: "error",
      restriction: "error",
    },
    rules: {
      "vite-plus/prefer-vite-plus-imports": "error",

      // Contradictions: the first rule of each pair is off, the second stays on.
      // import/no-named-export and import/prefer-default-export vs import/no-default-export.
      "import/no-named-export": "off",
      "import/prefer-default-export": "off",
      // eslint/no-undefined vs unicorn/no-null: together they leave no way to say "absent".
      "eslint/no-undefined": "off",
      // eslint/sort-imports vs the formatter's sortImports, which owns import order.
      "eslint/sort-imports": "off",
      // typescript/promise-function-async vs typescript/require-await: a function that implements
      // a Promise-returning contract without awaiting (a fetch stub) can't satisfy both.
      "typescript/promise-function-async": "off",
      // typescript/no-floating-promises asks for `void promise`; eslint/no-void allows exactly that.
      "eslint/no-void": ["error", { allowAsStatement: true }],
      // Type-only imports stay top-level (typescript/no-import-type-side-effects), so a module can
      // be imported twice: once for types, once for values.
      "import/consistent-type-specifier-style": ["error", "prefer-top-level"],
      "eslint/no-duplicate-imports": ["error", { allowSeparateTypeImports: true }],

      // Not applicable to this stack.
      // The automatic JSX runtime (React 17+) needs no React in scope.
      "react/react-in-jsx-scope": "off",
      // These three restrict syntax for pre-ES2017/2018/2020 targets; we target ES2023.
      "oxc/no-optional-chaining": "off",
      "oxc/no-async-await": "off",
      "oxc/no-rest-spread-properties": "off",
      // TypeScript signatures carry parameter and return types.
      "jsdoc/require-param": "off",
      "jsdoc/require-returns": "off",
      // Key order carries meaning: configs, CVA variants.
      "eslint/sort-keys": "off",
      // The conditional-render idiom; eslint/no-nested-ternary stays on.
      "eslint/no-ternary": "off",
      // className passthrough is the primitives' contract.
      "react/forbid-component-props": "off",

      // Contradicts typescript/consistent-return, which wants the explicit `return undefined`.
      "unicorn/no-useless-undefined": "off",
      // Reads every wrapped line of a multi-line `//` comment as a new sentence.
      "eslint/capitalized-comments": "off",

      // Cannot be satisfied: React and Vitest types are not deeply readonly.
      "typescript/prefer-readonly-parameter-types": "off",

      // Tuned, still on.
      "react/jsx-filename-extension": ["error", { extensions: [".tsx"] }],
      "eslint/one-var": ["error", "never"],
      "eslint/func-style": ["error", "declaration", { allowArrowFunctions: true }],
      "eslint/no-magic-numbers": [
        "error",
        {
          ignore: [-1, 0, 1, 2],
          ignoreArrayIndexes: true,
          ignoreDefaultValues: true,
          ignoreClassFieldInitialValues: true,
        },
      ],
      "eslint/max-statements": ["error", { max: 15 }],
      "eslint/max-lines-per-function": ["error", { max: 80, skipBlankLines: true, skipComments: true }],
      // openapi-fetch's methods are named after HTTP verbs.
      "eslint/new-cap": ["error", { capIsNewExceptions: ["GET", "POST", "PUT", "PATCH", "DELETE"] }],
      // Callbacks passed straight to a typed parameter take its type.
      "typescript/explicit-function-return-type": ["error", { allowExpressions: true }],
      "react/jsx-max-depth": ["error", { max: 6 }],
      // TanStack Router file routes export `Route` next to the component.
      "react/only-export-components": ["error", { allowExportNames: ["Route"] }],
      "unicorn/filename-case": [
        "error",
        { cases: { kebabCase: true, camelCase: true, pascalCase: true }, ignore: [String.raw`^__root\.tsx$`] },
      ],
      "import/no-unassigned-import": ["error", { allow: ["**/*.css"] }],
      // A module may use a type and re-export it; only pure pass-throughs must be `export from`.
      "unicorn/prefer-export-from": ["error", { checkUsedVariables: false }],
      // A file may keep small presentational helpers next to the component it exports.
      "react/no-multi-comp": ["error", { ignoreStateless: true }],
      // UI comes only from shadcn/ui (AGENTS.md, Web): React Aria is gone, and Radix and cmdk are reached
      // through the vendored components in src/components/ui, which alone may import them.
      "eslint/no-restricted-imports": [
        "error",
        {
          patterns: [
            { group: ["react-aria", "react-aria-components", "@react-aria/*", "react-stately"], message: REACT_ARIA },
            { group: ["radix-ui", "@radix-ui/*", "cmdk"], message: VENDORED_ONLY },
          ],
        },
      ],
    },
    overrides: [
      {
        // Config files must default-export (Playwright's globalSetup too); tools and e2e helpers run in Node.
        files: ["**/*.config.ts", "tools/**", "apps/web/scripts/**", "apps/web/e2e/**"],
        rules: {
          // Command-line scripts talk to the terminal and may import the app's shared options.
          "eslint/no-console": "off",
          "node/no-top-level-await": "off",
          "unicorn/no-process-exit": "off",
          "import/no-relative-parent-imports": "off",
          "import/no-default-export": "off",
          "import/no-nodejs-modules": "off",
          "node/no-process-env": "off",
          "node/no-sync": "off",
        },
        plugins: ["node"],
      },
      // Served as they are, unbundled: plain scripts, not modules.
      { files: ["apps/web/public/**"], rules: { "import/unambiguous": "off" } },
      {
        // TanStack Router file routes pass their component to `createFileRoute` and export only
        // `Route`, which the rule reads as a file that exports no component.
        files: ["apps/web/src/routes/**"],
        rules: { "react/only-export-components": "off" },
      },
      {
        // The primitives wrap shadcn/ui components (and, until they are all moved, React Aria) and
        // forward every prop by design, the button's `type` included (the caller or the wrapper sets it).
        files: ["apps/web/src/ui/**"],
        rules: { "react/jsx-props-no-spreading": "off", "react/button-has-type": "off" },
      },
      {
        // shadcn/ui source, vendored by `shadcn add` (AGENTS.md, Web). It stays close to upstream so
        // `shadcn add --diff` shows only our changes; these rules contradict its house style and are
        // off here only. Correctness rules stay on, and the tokens, Paraglide and 44 px rules apply.
        files: ["apps/web/src/components/ui/**"],
        rules: {
          // Every component forwards its props to the Radix part it wraps.
          "react/jsx-props-no-spreading": "off",
          // Component types are inferred from the Radix parts they wrap (React.ComponentProps<…>).
          "typescript/explicit-function-return-type": "off",
          "typescript/explicit-module-boundary-types": "off",
          // `import * as React` and `import { Dialog as DialogPrimitive } from "radix-ui"` are upstream's.
          "import/no-namespace": "off",
          // A component file exports its cva variants next to the component (buttonVariants).
          "react/only-export-components": "off",
          // Compound components (Dialog, DialogContent, DialogTitle…) live in one file.
          "react/no-multi-comp": "off",
          "import/max-dependencies": "off",
          "eslint/max-lines": "off",
          "eslint/max-lines-per-function": "off",
          // Upstream's arrow bodies and `function` components, kept for a clean diff.
          "eslint/arrow-body-style": "off",
          "eslint/func-style": "off",
          "typescript/consistent-type-definitions": "off",
          // Radix and cmdk are what these files wrap; React Aria stays banned.
          "eslint/no-restricted-imports": [
            "error",
            {
              patterns: [
                {
                  group: ["react-aria", "react-aria-components", "@react-aria/*", "react-stately"],
                  message: REACT_ARIA,
                },
              ],
            },
          ],
        },
      },
      {
        // shadcn's chart, kept as upstream wrote it (shadcn 4.24.1) so `shadcn add chart --diff` shows only
        // our restyle. These are the rules upstream's code breaks, off for this one file and no other:
        // the rest of src/components/ui keeps them, and so does everything outside it.
        files: ["apps/web/src/components/ui/chart.tsx"],
        rules: {
          // `return null`, `createContext<… | null>(null)` and `!= null`.
          "unicorn/no-null": "off",
          "eslint/no-eq-null": "off",
          "eslint/eqeqeq": "off",
          // Truthiness tests on nodes, strings and optional props (`!value`, `payload?.length`).
          "typescript/strict-boolean-expressions": "off",
          "unicorn/explicit-length-check": "off",
          "eslint/no-negated-condition": "off",
          "unicorn/no-negated-condition": "off",
          // Recharts types a payload's datum as `any`, and upstream reads and casts it.
          "typescript/no-unsafe-type-assertion": "off",
          "typescript/no-unsafe-assignment": "off",
          "typescript/no-unsafe-member-access": "off",
          "typescript/no-unsafe-argument": "off",
          "typescript/no-unnecessary-type-assertion": "off",
          "typescript/restrict-template-expressions": "off",
          // Recharts 3.11 deprecates the legend's `verticalAlign`, which upstream still reads.
          "typescript/no-deprecated": "off",
          // Inline `style` objects, a context value built in render, and index keys for payload rows.
          "react-perf/jsx-no-new-object-as-prop": "off",
          "react/jsx-no-constructed-context-values": "off",
          "react/no-array-index-key": "off",
          // The chart's colour variables go into a <style> through dangerouslySetInnerHTML. They come from
          // the `config` prop: pass constants and contract variables only, never text a person typed.
          "react/no-danger": "off",
          // Upstream's order and shape: helpers after their callers, an arrow component, an early export.
          "eslint/no-use-before-define": "off",
          "react/function-component-definition": "off",
          "import/exports-last": "off",
          "eslint/no-shadow": "off",
          "eslint/complexity": "off",
          // `uniqueId.replace(/:/g, "")`.
          "unicorn/prefer-string-replace-all": "off",
          "eslint/require-unicode-regexp": "off",
        },
      },
      {
        // Vitest rules apply to Vitest files only.
        files: testFiles,
        plugins: ["vitest"],
        rules: {
          // Test data is literal text, in whatever locale the test needs.
          "react/jsx-no-literals": "off",
          // The rule set's other side, prefer-importing-vitest-globals, stays on; and require-hook
          // stays on against no-hooks.
          "vitest/no-importing-vitest-globals": "off",
          "vitest/no-hooks": "off",
          // The global testTimeout applies to every test.
          "vitest/require-test-timeout": "off",
          // Contradict vitest/prefer-strict-boolean-matchers, which stays on.
          "vitest/prefer-to-be-truthy": "off",
          "vitest/prefer-to-be-falsy": "off",
          // Contradicts vitest/prefer-called-times, which stays on: each autofixes into the other.
          "vitest/prefer-called-once": "off",
          // prefer-describe-function-title passes a function as the title.
          "vitest/valid-title": ["error", { ignoreTypeOfDescribeName: true }],
          "vitest/prefer-expect-assertions": ["error", { onlyFunctionsWithAsyncKeyword: true }],
        },
      },
      {
        // Tests and e2e specs: data literals and long blocks are the point.
        files: [...testFiles, "**/e2e/**"],
        rules: {
          "eslint/no-magic-numbers": "off",
          "eslint/max-lines-per-function": "off",
          "eslint/max-statements": "off",
        },
      },
    ],
    ignorePatterns: generated,
    options: { typeAware: true, typeCheck: true },
  },
  test: {
    projects: ["apps/*", "packages/*"],
    // `--changed` follows the import graph from the diff; these files reach every test.
    forceRerunTriggers: [
      "**/package.json/**",
      "**/pnpm-lock.yaml/**",
      "**/{vite,vitest}.config.*/**",
      "**/tsconfig*.json/**",
    ],
    passWithNoTests: true,
  },
  run: {
    cache: true,
  },
});
