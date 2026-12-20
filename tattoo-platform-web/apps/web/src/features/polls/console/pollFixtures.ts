import type { Poll, PollResults } from "./pollQueries.ts";

const POLL_ID = "70000000-0000-4000-8000-000000000001";
const ROSES = "71000000-0000-4000-8000-000000000001";
const SNAKES = "71000000-0000-4000-8000-000000000002";
const FINE_LINE = "60000000-0000-4000-8000-000000000001";
const CLIENT_ID = "00000000-0000-4000-8000-0000000000aa";

const DRAFT: Poll = {
  id: POLL_ID,
  question: "Qual é o próximo flash?",
  state: "draft",
  options: [
    { id: ROSES, label: "Rosas" },
    { id: SNAKES, label: "Cobras", styleId: FINE_LINE },
  ],
  createdAt: "2026-12-10T10:00:00Z",
};
const OPEN: Poll = { ...DRAFT, state: "open" };
const CLOSED: Poll = { ...DRAFT, state: "closed" };

/** Ana gave a handle only; Rui came by a personal link and already is a client. */
const RESULTS: PollResults = {
  options: [
    { id: ROSES, label: "Rosas", votes: 1 },
    { id: SNAKES, label: "Cobras", votes: 1 },
  ],
  voters: [
    { name: "Ana", handle: "ana.tattoo", optionId: ROSES },
    { name: "Rui", handle: "rui", clientId: CLIENT_ID, optionId: SNAKES },
  ],
};

export { CLIENT_ID, CLOSED, DRAFT, FINE_LINE, OPEN, POLL_ID, RESULTS, ROSES, SNAKES };
