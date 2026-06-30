# lb-lesson

A hands-on demo for learning how an HTTP load balancer distributes traffic
across multiple backend instances. Three identical Go services run behind an
NGINX reverse proxy that exposes two different load-balancing strategies side
by side: **round-robin** and **sticky sessions**.

## Architecture

```
                 ┌──────────────────────── NGINX (:8888) ─────────────────────────┐
                 │                                                            │
   client ──────►│  /rr    ──►  upstream roundrobin  (default round-robin)       │
                 │  /sticky──►  upstream sticky     (hash $cookie_session)      │
                 └─────────┬──────────────┬──────────────┬──────────────────────┘
                           │              │              │
                         server1:8080  server2:8080  server3:8080
```

- **server1 / server2 / server3** — three instances of the same Go HTTP server
  (`server<N>/main.go`), differentiated only by the `SERVER_TITLE` env var.
  Each one:
  - listens on `:8080`
  - serves `GET /healthz` → `200 ok` (used by Docker healthchecks)
  - serves `GET /`  → an HTML card showing the instance title, a per-process
    hit counter, the request's `session` cookie, and the container hostname
  - issues a `session` cookie (HttpOnly, SameSite=Lax, 24h) on first visit
- **nginx** — terminates client requests on `:8888` and proxies them to the
  backends via two upstreams defined in `nginx/nginx.conf`:
  - `roundrobin` — NGINX's default weighted round-robin
  - `sticky` — `hash $cookie_session consistent`, so a given `session` cookie
    is always routed to the same backend

## Project layout

```
.
├── docker-compose.yml      # orchestrates 3 backends + nginx
├── nginx/
│   └── nginx.conf          # upstreams + proxy locations
├── server1/                # Go backend (title "SERVER 1")
│   ├── Dockerfile          # multi-stage build, runs as non-root uid 10001
│   ├── go.mod
│   └── main.go
├── server2/                # identical backend (title "SERVER 2")
└── server3/                # identical backend (title "SERVER 3")
```

The three server directories contain the same source; only the `SERVER_TITLE`
environment variable set in `docker-compose.yml` differs.

## Requirements

- Docker with the Compose plugin (v2)

## Run

```bash
docker compose up --build
```

NGINX waits for all three backends to report healthy (via `depends_on:
service_healthy`) before starting, so the proxy is only reachable once every
backend is up.

Browse to:

| URL                     | Strategy   | What you'll see                                   |
|-------------------------|------------|---------------------------------------------------|
| http://localhost:8888/rr    | Round-robin | The title cycles through SERVER 1/2/3 on refresh. |
| http://localhost:8888/sticky| Sticky      | The title stays on whichever server first served the `session` cookie. Open in a private window to get a new sticky target. |

The HTML card also displays the **Host** (container hostname) and **Session**
ID so you can confirm which backend handled each request and that the session
cookie is being preserved.

## Try it from the shell

```bash
# Round-robin: title should rotate across requests
for i in $(seq 6); do
  curl -s http://localhost:8888/rr | grep -o 'SERVER [0-9]'
done

# Sticky: with a saved cookie jar, the title stays constant
curl -sc /tmp/cj -s http://localhost:8888/sticky | grep -o 'SERVER [0-9]'
curl -sb /tmp/cj -s http://localhost:8888/sticky | grep -o 'SERVER [0-9]'
curl -sb /tmp/cj -s http://localhost:8888/sticky | grep -o 'SERVER [0-9]'
```

You can also inspect which backend answered via response headers:

```bash
curl -sI http://localhost:8888/rr | grep -i 'x-backend-host\|server'
```

## Observing failures / scaling

The backends use `restart: unless-stopped` and healthchecks, so this setup is
useful for experimenting with failure and scaling scenarios:

```bash
# Take a backend out — NGINX will stop sending it traffic after the upstream
# is re-resolved; remaining requests go to the other two.
docker compose stop server2

# Bring it back
docker compose start server2

# Watch the hit counters diverge per instance
docker compose logs -f server1 server2 server3
```

## Configuration reference

| Variable        | Where                         | Default    | Purpose                                  |
|-----------------|-------------------------------|------------|------------------------------------------|
| `SERVER_TITLE`  | `docker-compose.yml` per server | `SERVER` | Label shown on the card / `Server` header |
| `PORT`          | read in `main.go`             | `8080`     | Backend listen port                       |

NGINX is configured entirely via the bind-mounted `nginx/nginx.conf` (read-only);
edit it and `docker compose restart nginx` to try other strategies (e.g.
`least_conn`, `ip_hash`, weighted `server ... weight=N`).

## Lessons this demo illustrates

1. **Round-robin** spreads requests evenly but is stateless — a client may hit
   a different backend each time, so any server-side state (sessions, caches)
   must be shared or externalized.
2. **Sticky sessions** pin a client to a backend via the `session` cookie so
   server-side state stays local — but a pinned backend becoming a hot spot or
   failing can hurt that client disproportionately.
3. **Healthchecks + `depends_on`** keep the proxy from routing to backends
   that aren't ready, and let the cluster recover automatically.
