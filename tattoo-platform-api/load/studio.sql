-- Fills the studio :'slug' (made with cmd/create-studio) with years of work, for the load test. Run by
-- load/run.sh alone, as app_owner, on the database that script makes and drops.
--
-- Four artists, 5000 clients, 40 000 things they did, 60 000 page views of theirs, 8000 past sessions and
-- 400 to come, 3000 requests, 400 posts. Values follow the row's number, so every run has the same data.
\set ON_ERROR_STOP on
BEGIN;
SELECT id AS tenant FROM tenants WHERE slug = :'slug' \gset
SELECT set_config('app.tenant_id', :'tenant', true), set_config('app.role', 'system', true) \g /dev/null

INSERT INTO users (email)
SELECT :'slug' || '-artist' || n || '@example.com' FROM generate_series(1, 4) n;
INSERT INTO memberships (user_id, tenant_id, role)
SELECT id, :'tenant', 'artist' FROM users WHERE email LIKE :'slug' || '-artist%';

CREATE TEMP TABLE artist ON COMMIT DROP AS
SELECT (row_number() OVER (ORDER BY email))::int - 1 AS n, id FROM users WHERE email LIKE :'slug' || '-artist%';
CREATE TEMP TABLE style ON COMMIT DROP AS
SELECT (row_number() OVER (ORDER BY position, id))::int - 1 AS n, id, count(*) OVER ()::int AS total
FROM styles WHERE group_id IN (SELECT id FROM style_groups WHERE target = 'post');

INSERT INTO agenda_artists (tenant_id, user_id, display_name, bookable_online)
SELECT :'tenant', id, 'Artist ' || n, true FROM artist;
INSERT INTO agenda_settings (tenant_id, booking_enabled) VALUES (:'tenant', true)
ON CONFLICT (tenant_id) DO UPDATE SET booking_enabled = true;
INSERT INTO availability_rules (tenant_id, artist_user_id, weekday, starts_min, ends_min)
SELECT :'tenant', id, d, 600, 1140 FROM artist, generate_series(1, 6) d;
INSERT INTO services (tenant_id, name, price_cents, duration_minutes, bookable_online, position)
SELECT :'tenant', 'Service ' || n, n * 5000, 60, true, n FROM generate_series(1, 6) n;

CREATE TEMP TABLE client ON COMMIT DROP AS
SELECT n, gen_random_uuid() AS id FROM generate_series(0, 4999) n;
INSERT INTO clients (tenant_id, id, name, email, phone_e164, instagram_handle, created_at, locale, source)
SELECT :'tenant', id, (ARRAY['Ana', 'Rui', 'Marta', 'Diogo', 'Inês', 'Tiago', 'Sofia', 'João'])[n % 8 + 1] || ' ' ||
    (ARRAY['Silva', 'Costa', 'Lobo', 'Reis', 'Melo', 'Pinto', 'Cruz'])[n % 7 + 1] || ' ' || n,
  'client' || n || '@example.com', '+3519' || (10000000 + n), 'client.' || n,
  now() - n % 1000 * interval '1 day', 'pt-PT', (ARRAY['instagram', 'referral', 'walk_in', 'website'])[n % 4 + 1]
FROM client;
INSERT INTO client_artists (tenant_id, client_id, user_id)
SELECT :'tenant', c.id, a.id FROM client c JOIN artist a ON a.n = c.n % 4;
INSERT INTO consents (tenant_id, client_id, channel, status, proof, wording_version)
SELECT :'tenant', id, channel, 'granted', 'load test', 'v1'
FROM client, unnest(ARRAY['email', 'whatsapp', 'insights']) channel WHERE n % 3 = 0;

INSERT INTO client_events (tenant_id, client_id, kind, value_cents, occurred_at)
SELECT :'tenant', c.id, (ARRAY['session', 'booking_kept', 'reply', 'shop_purchase'])[e.n % 4 + 1],
  CASE WHEN e.n % 2 = 0 THEN 0 ELSE e.n % 300 * 100 END, now() - (e.n::bigint * 7919 % 1000) * interval '1 day'
FROM generate_series(0, 39999) e(n) JOIN client c ON c.n = e.n % 5000;
INSERT INTO client_signals (tenant_id, client_id, kind, style_id, day, occurred_at)
SELECT :'tenant', c.id, 'style_view', s.id, current_date - v.d, now() - v.d * interval '1 day'
FROM (SELECT n, (n::bigint * 7919 % 400)::int AS d FROM generate_series(0, 59999) n) v
JOIN client c ON c.n = v.n % 5000 JOIN style s ON s.n = v.n % s.total
ON CONFLICT DO NOTHING;
INSERT INTO client_scores (tenant_id, client_id, score, tier_id, components, computed_at)
SELECT :'tenant', c.id, c.n % 1000,
  (SELECT id FROM vip_tiers WHERE min_score <= c.n % 1000 ORDER BY min_score DESC LIMIT 1),
  jsonb_build_object('raw', c.n % 1000, 'score', c.n % 1000, 'recency', 1, 'replies', 1, 'sessions', 2,
    'spend_points', 100, 'bookings_kept', 2, 'shop_purchases', 1, 'referrals_converted', 0), now()
FROM client c;
INSERT INTO client_engagement (tenant_id, client_id, score, status, first_at, last_at, computed_at)
SELECT :'tenant', id, n % 100, (ARRAY['new', 'active', 'fading', 'lost'])[n % 4 + 1],
  now() - interval '300 days', now() - n % 200 * interval '1 day', now()
FROM client;

-- One session an hour and artist: the past ones from 10:00 over 400 days, then 20 days of five a day.
INSERT INTO appointments (tenant_id, artist_user_id, client_id, service_name, price_cents, starts_at, ends_at,
  status, confirmed_at)
SELECT :'tenant', a.id, c.id, 'Service 1', 10000, t.at, t.at + interval '1 hour',
  CASE WHEN g.d < 0 THEN 'completed' ELSE 'confirmed' END, now()
FROM generate_series(-400, 20) g(d), generate_series(0, 4) h, artist a, LATERAL (SELECT
    (current_date + g.d + time '10:00' + h * interval '1 hour') AT TIME ZONE 'Europe/Lisbon' AS at) t,
  client c
WHERE g.d <> 0 AND c.n = ((g.d + 400) * 20 + h * 4 + a.n) % 5000;

INSERT INTO intakes (tenant_id, status, client_id, name, phone_e164, locale, source, style_id, idea, view, zone, side,
  width_cm, budget_acknowledged, mode, created_at)
SELECT :'tenant', (ARRAY['new', 'replied', 'booked', 'archived'])[i.n % 4 + 1], c.id, 'Visitor ' || i.n,
  '+3519' || (20000000 + i.n), 'pt-PT', 'instagram', s.id, 'A swallow in flight, number ' || i.n,
  'front', 'forearm', 'left', 12, true, 'form', now() - i.n % 360 * interval '1 day'
FROM generate_series(0, 2999) i(n) JOIN style s ON s.n = i.n % s.total
LEFT JOIN client c ON c.n = i.n AND i.n % 2 = 0;

CREATE TEMP TABLE post ON COMMIT DROP AS
SELECT n, gen_random_uuid() AS id, gen_random_uuid() AS media FROM generate_series(0, 399) n;
INSERT INTO posts (tenant_id, id, artist_user_id, title, caption, state, published_at)
SELECT :'tenant', p.id, a.id, 'Piece ' || p.n, 'Healed after a month.', 'published', now() - p.n * interval '1 day'
FROM post p JOIN artist a ON a.n = p.n % 4;
INSERT INTO media (tenant_id, id, kind, content_type, bytes, state, width, height, widths, variant_widths,
  variant_heights, variant_format, created_by)
SELECT :'tenant', media, 'post', 'image/jpeg', 900000, 'ready', 1200, 1500, '{400,800,1200}', '{400,800,1200}',
  '{500,1000,1500}', 'jpg', a.id
FROM post p JOIN artist a ON a.n = p.n % 4;
INSERT INTO post_media (tenant_id, post_id, media_id, position, alt)
SELECT :'tenant', id, media, 0, 'A tattoo' FROM post;
INSERT INTO post_styles (tenant_id, post_id, style_id)
SELECT :'tenant', p.id, s.id FROM post p JOIN style s ON s.n IN (p.n % s.total, (p.n + 3) % s.total);
INSERT INTO post_view_daily (tenant_id, post_id, day, views)
SELECT :'tenant', id, current_date - d, 1 + (n + d) % 40 FROM post, generate_series(0, 89) d;
INSERT INTO style_view_daily (tenant_id, style_id, day, views)
SELECT :'tenant', id, current_date - d, 1 + (n + d) % 90 FROM style, generate_series(0, 89) d;
COMMIT;
