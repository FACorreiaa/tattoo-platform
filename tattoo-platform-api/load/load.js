// The load of load/run.sh, at a pace far over a pilot's: 40 requests a second from visitors, 20 from the
// console and 7 writes, for a minute. The limits are the design spec's: 95% of the reads of each kind
// within 150 ms, and of the writes within 300 ms. Every answer must also be the right one, so that a quick
// 429 or 500 does not pass for speed.
import exec from "k6/execution";
import http from "k6/http";
import { check, sleep } from "k6";

const { BASE, OUT, SLUG } = __ENV;
const PUBLIC = `${BASE}/public/studios/${SLUG}`;
const DAY_MS = 86_400_000;
const READ = "p(95)<150";
const WRITE = "p(95)<300";

const VISITOR = ["studio", "posts", "posts-tag", "post", "styles", "tags", "intake", "booking", "slots"];
const CONSOLE = [
  "me", "clients", "clients-search", "client", "client-insights", "ranking", "agenda-week", "agenda-month",
  "requests", "overview", "insights-requests", "engagement", "posts-console",
];
const WRITES = ["signal", "draft", "request", "client-new", "session-new", "session-done"];

/** `rate` a second for `duration`, whether or not the answers keep up. */
const steady = (run, rate) => ({
  executor: "constant-arrival-rate", exec: run, rate, timeUnit: "1s", duration: __ENV.DURATION || "60s",
  preAllocatedVUs: rate * 2, maxVUs: rate * 10,
});

export const options = {
  scenarios: { visitor: steady("visitor", 40), staff: steady("staff", 20), writes: steady("writes", 3) },
  setupTimeout: "60s",
  summaryTrendStats: ["count", "med", "p(95)", "p(99)", "max"],
  thresholds: {
    checks: ["rate==1"],
    dropped_iterations: ["count==0"],
    ...Object.fromEntries([...VISITOR, ...CONSOLE].map((name) => [`http_req_duration{name:${name}}`, [READ]])),
    ...Object.fromEntries(WRITES.map((name) => [`http_req_duration{name:${name}}`, [WRITE]])),
  },
};

/** Another caller each time, as through the ingress: the limits are per address. */
function caller() {
  const n = exec.scenario.iterationInTest;
  const lane = { visitor: 1, staff: 2, writes: 3 }[exec.scenario.name];
  return { "X-Forwarded-For": `10.${lane}.${Math.floor(n / 250) % 250}.${(n % 250) + 1}` };
}

function ask(name, method, url, body, headers, status) {
  const response = http.request(method, url, body === undefined ? null : JSON.stringify(body), {
    headers: { ...(body === undefined ? {} : { "Content-Type": "application/json" }), ...headers },
    tags: { name },
  });
  if (!check(response, { [`${name} answers ${status}`]: (r) => r.status === status })) {
    console.error(`${name}: ${response.status} ${String(response.body).slice(0, 200)}`);
  }
  return response;
}

/** Signs the owner in once, and takes the ids that the requests use. */
export function setup() {
  const email = `${SLUG}@example.com`;
  http.post(`${BASE}/auth/magic-link`, JSON.stringify({ email }), { headers: { "Content-Type": "application/json" } });
  let token;
  for (let i = 0; i < 50 && token === undefined; i++) {
    sleep(0.2);
    const mail = http.get(`${BASE}/dev/outbox/latest?email=${encodeURIComponent(email)}`);
    token = mail.status === 200 ? /token=([\w-]+)/.exec(mail.json("text"))?.[1] : undefined;
  }
  const signedIn = http.post(`${BASE}/auth/magic-link/verify`, JSON.stringify({ token }), {
    headers: { "Content-Type": "application/json" },
  });
  const auth = { Authorization: `Bearer ${signedIn.cookies.tp_session[0].value}` };
  const staff = { ...auth, "X-Tp-Tenant": http.get(`${BASE}/me`, { headers: auth }).json("activeTenantId") };
  const list = (url, headers) => http.get(url, { headers }).json();
  const booking = list(`${PUBLIC}/booking`, {});
  return {
    staff,
    artists: list(`${BASE}/agenda/artists`, staff).items.map((artist) => artist.userId),
    clients: list(`${BASE}/clients`, staff).items.map((client) => client.id),
    posts: list(`${PUBLIC}/posts?limit=24`, {}).items.map((post) => post.id),
    styles: list(`${PUBLIC}/styles`, {}).items.map((style) => style.id),
    offer: { service: booking.services[0].id, artist: booking.artists[0].id },
  };
}

const turn = (list) => list[exec.scenario.iterationInTest % list.length];
const day = (offset) => new Date(Date.now() + offset * DAY_MS).toISOString();

export function visitor({ offer, posts, styles }) {
  const name = turn(VISITOR);
  const url = {
    studio: "", posts: "/posts", "posts-tag": `/posts?tag=${turn(styles)}`, post: `/posts/${turn(posts)}`,
    styles: "/styles", tags: "/tags", intake: "/intake", booking: "/booking",
    slots: `/booking/slots?serviceId=${offer.service}&artistId=${offer.artist}&from=${day(1).slice(0, 10)}&days=31`,
  }[name];
  ask(name, "GET", PUBLIC + url, undefined, caller(), 200);
}

export function staff({ clients, staff: headers }) {
  const name = turn(CONSOLE);
  const url = {
    me: "/me", clients: "/clients", "clients-search": "/clients?q=marta", client: `/clients/${turn(clients)}`,
    "client-insights": `/clients/${turn(clients)}/insights`, ranking: "/vip/ranking",
    "agenda-week": `/agenda?from=${day(-3)}&to=${day(4)}`, "agenda-month": `/agenda?from=${day(-20)}&to=${day(20)}`,
    requests: "/intakes?status=new", overview: "/insights/overview", "insights-requests": "/insights/requests",
    engagement: "/insights/engagement?order=most", "posts-console": "/posts",
  }[name];
  ask(name, "GET", `${BASE}${url}`, undefined, { ...headers, ...caller() }, 200);
}

/** A visitor sends a request, and the studio adds a client and books, then closes, a session. */
export function writes({ artists, staff: headers, styles }) {
  const n = exec.scenario.iterationInTest;
  const from = caller();
  const console_ = { ...headers, ...from };
  if (n % 2 === 0) {
    ask("signal", "POST", `${PUBLIC}/signals`, { kind: "style_view", styleId: turn(styles) }, from, 204);
    const draft = ask("draft", "POST", `${PUBLIC}/intake/sessions`, undefined, from, 201).json("token");
    ask("request", "POST", `${PUBLIC}/intakes`, {
      source: "instagram", firstTattoo: true, coverUp: false, idea: "A swallow in flight.",
      placement: { view: "front", zone: "forearm", side: "left" }, widthCm: 14, referenceMediaIds: [],
      budgetAcknowledged: true, asKnownClient: false, name: `Visitor ${n}`, phone: `+3519${30_000_000 + n}`,
      preferredDays: ["sat"], locale: "pt-PT", mode: "form",
    }, { ...from, "X-Tp-Intake": draft }, 201);
    return;
  }
  const client = ask("client-new", "POST", `${BASE}/clients`, {
    name: `New client ${n}`, phone: `+3519${40_000_000 + n}`,
  }, console_, 201).json("id");
  // An hour of its own, from 600 days back: the studio's own sessions start 400 days ago.
  const startsAt = new Date(Date.now() - 600 * DAY_MS + n * 3_600_000).toISOString();
  const session = ask("session-new", "POST", `${BASE}/agenda/appointments`, {
    artistId: turn(artists), startsAt, durationMinutes: 60, serviceName: "Swallow", priceCents: 12_000,
    clientId: client, notifyClient: false,
  }, console_, 201).json("appointment.id");
  ask("session-done", "POST", `${BASE}/agenda/appointments/${session}/outcome`, {
    outcome: "completed", valueCents: 12_000,
  }, console_, 200);
}

export function handleSummary({ metrics }) {
  const rows = [...VISITOR, ...CONSOLE, ...WRITES].map((name) => {
    const metric = metrics[`http_req_duration{name:${name}}`];
    const { count, med, max, "p(95)": p95, "p(99)": p99 } = metric.values;
    const ok = Object.values(metric.thresholds).every((threshold) => threshold.ok);
    const cells = [med, p95, p99, max].map((ms) => ms.toFixed(0).padStart(7)).join("");
    return `${name.padEnd(20)}${String(count).padStart(7)}${cells}  ${ok ? "" : "TOO SLOW"}`;
  });
  const { checks, dropped_iterations: dropped } = metrics;
  const text = [
    `${"ms".padEnd(20)}${["count", "median", "95%", "99%", "max"].map((head) => head.padStart(7)).join("")}`,
    ...rows,
    `right answers: ${(checks.values.rate * 100).toFixed(2)}%; not sent in time: ${dropped?.values.count ?? 0}`,
    "",
  ].join("\n");
  return { stdout: text, [OUT]: JSON.stringify(metrics) };
}
