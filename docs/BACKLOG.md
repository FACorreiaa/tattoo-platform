# Tattoo platform: backlog

UI/UX work that is not done. Phases and their plans are in `docs/superpowers/plans/`. IDs are stable: never renumber. Move a finished item to a **Done** section at the end, with its pull request.

## UI/UX audit (2027-01-02)

Measured against the UI rules in this repo's agent files (`0d77946` on `main`). Code was read and public pages and stored screenshots were looked at; nothing was run on a phone. Order: what blocks use or access first, then what people see, then tokens. Where a rule and `DESIGN.md` disagreed, the rule won and `DESIGN.md` was changed, so until an item here is done the code is behind the document.

| Rule | Web |
| --- | --- |
| Tokens only | pass |
| No starter-kit look | pass |
| Stop boxing everything | pass |
| Cut badge and icon noise | pass |
| Typography discipline | pass |
| Tight, specific copy | **no** |
| No gratuitous gamification | pass |
| Contrast | pass |
| Customize primitives | pass |
| Layout and responsive range | partly |
| Full state coverage | partly |
| Semantics and accessibility | pass |
| Task-first navigation | pass |

**Not verified visually:**

- Every console screen under /app, and /auth/verify: they need a sign-in. Judged from code and the repo's own e2e sweep only.
- A studio page with photos: hero image with the name over its fade, gallery, filter sheet, services, guest spots, post page. The public test address has no demo studio and the one studio found has no published photo.
- The booking form with free hours, the private booking link, the poll page and the unsubscribe page: no public example to open.
- Steps 2 to 5 of the intake form: going on means pressing the form's button.
- The cyberpunk theme: the live site ships studio-ink. Other locales than English (the headless browser's language).
- Long strings: a 40-character studio name in the sticky header, a long email in the sidebar, 500+ clients.
- Real 200% browser zoom and ultrawide widths: 640 px and 1280 px were loaded instead; no axe run of mine, and no screenshot goldens exist in the repo.

### UIX-001 · Name the object on bare Save, Send and Continue buttons · S

Ten buttons say only 'Guardar', 'Enviar' or 'Continuar', so the label alone does not say what is saved or sent. The intake form's step button is the 'Continue' the rule forbids by name. Rule: Tight, specific copy. Severity: visible.

**Evidence:** `tattoo-platform-web/apps/web/messages/pt-PT.json:819`, `tattoo-platform-web/apps/web/messages/pt-PT.json:963`, `tattoo-platform-web/apps/web/messages/pt-PT.json:802`, `tattoo-platform-web/apps/web/messages/pt-PT.json:239`, `tattoo-platform-web/apps/web/src/features/intake/StepFrame.tsx:99`. 10 matches: `git grep -nP '": "(Guardar|Enviar|Continuar)",?$' -- tattoo-platform-web/apps/web/messages/pt-PT.json`.

**Done when:** The count command prints nothing, the same keys in en.json and es.json name their object too, and DESIGN.md quotes the new labels.

### UIX-002 · Replace the ' · ' chains in agenda, booking and request rows · M

Rows show price, duration, deposit, body zone, style and artist as one line strung together with middle dots, which is hard to scan and is read aloud as one run. Rule: Tight, specific copy. Severity: visible.

**Evidence:** `tattoo-platform-web/apps/web/src/features/agenda/AgendaRow.tsx:72`, `tattoo-platform-web/apps/web/src/features/agenda/ServiceRow.tsx:21`, `tattoo-platform-web/apps/web/src/features/booking/bookingText.ts:20`, `tattoo-platform-web/apps/web/src/features/agenda/LeadSummary.tsx:59`, `tattoo-platform-web/apps/web/src/features/agenda/ReminderCard.tsx:62`. 10 matches: `git grep -nP 'join\(" · "\)' -- tattoo-platform-web/apps/web/src ':!*.test.*'`.

**Done when:** The count command prints nothing: each fact is its own element (a definition list, or separate spans with a gap), or a sentence from the message files.

### UIX-003 · Page the clients and portfolio lists · M

The clients screen and the portfolio screen draw every row the API returns in one list, and the API query has no limit. A studio with 500 or more clients gets one very long page on every visit and on every search. Rule: Full state coverage. Severity: visible.

**Evidence:** `tattoo-platform-web/apps/web/src/features/clients/ClientList.tsx:78`, `tattoo-platform-web/apps/web/src/features/portfolio/PortfolioList.tsx:59`, `tattoo-platform-api/db/queries/clients.sql:49`, `tattoo-platform-api/db/queries/posts.sql:26`.

**Done when:** Both lists load a bounded page and add more with 'Ver mais', as the requests list does (useIntakePages), and a test renders 500 rows.

### UIX-004 · Show a long studio name and a long email in full · S

The sticky header of a studio's page cuts the studio's name with an ellipsis when it does not fit, which is the case at 200% zoom. In the console sidebar a long email is cut too, and the menu line that has it in full is hidden on wide screens. Rule: Layout and responsive range. Severity: tokens and consistency.

**Evidence:** `tattoo-platform-web/apps/web/src/features/studio/StudioHeader.tsx:85`, `tattoo-platform-web/apps/web/src/features/session/AccountMenu.tsx:50`, `tattoo-platform-web/apps/web/src/features/session/AccountMenu.tsx:63`. 2 matches: `git grep -nP '\btruncate\b' -- tattoo-platform-web/apps/web/src ':!*.test.*'`.

**Done when:** The count command prints nothing, or each cut text is shown in full somewhere a keyboard and a pointer both reach at every width, and a 40-character studio name is readable at 640 px.

### UIX-005 · Lay out the 'How it works' steps as a sequence, not three equal columns · S

A studio page with no photos shows three identical columns from 768 px up, each a number, a title and a sentence: the three-feature row of a template. Seen live at 1280 px. Rule: Layout and responsive range. Severity: tokens and consistency.

**Evidence:** `tattoo-platform-web/apps/web/src/features/studio/HowItWorks.tsx:18`, `tattoo-platform-web/apps/web/src/features/studio/HowItWorks.tsx:21`.

**Done when:** The steps read as one ordered list in a single column within container-prose at every width, or the owner keeps the row and says so in DESIGN.md section 8 (it asks only for three numbered steps).

### UIX-006 · Make CI enforce the UI rules · M

The default palette is already off and axe already visits all 36 routes in both themes, light and dark. It does so at 390 px only, once per screen with data in it, and nothing catches one-off class values, bare button labels or cut-off text. Rule: self-check. Severity: tokens and consistency.

**Done when:** the axe sweep also runs at 1280 px and on the loading, empty and error states; lint refuses arbitrary values in class strings; `tools/check-i18n.ts` refuses a button that only says "Guardar", "Enviar" or "Continuar", and a ` · ` join; and a test at 640 px reports text that is cut off.

