package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync/atomic"
	"time"
)

var hits atomic.Uint64

func newSessionID() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func renderCard(w http.ResponseWriter, title, session, host string, hits uint64) {
	short := session
	if len(short) > 16 {
		short = short[:16] + "…"
	}
	now := time.Now().Format(time.RFC3339Nano)
	fmt.Fprintf(w, `<!doctype html>
<html lang="en"><head>
<meta charset="utf-8">
<title>%s</title>
<meta name="viewport" content="width=device-width,initial-scale=1">
<style>
  :root { color-scheme: dark; }
  * { box-sizing: border-box; }
  body {
    margin: 0; min-height: 100vh; display: grid; place-items: center;
    background: radial-gradient(1200px 600px at 50%% -10%%, #1e293b 0, #0f172a 60%%, #020617 100%%);
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
    color: #e2e8f0; padding: 24px;
  }
  .card {
    width: min(560px, 100%%);
    background: linear-gradient(180deg, rgba(30,41,59,.85), rgba(15,23,42,.85));
    border: 1px solid rgba(148,163,184,.18);
    border-radius: 18px;
    box-shadow: 0 20px 50px rgba(0,0,0,.45), inset 0 1px 0 rgba(255,255,255,.04);
    padding: 28px 30px;
    backdrop-filter: blur(6px);
  }
  .badge {
    display: inline-block; padding: 4px 10px; border-radius: 999px;
    background: rgba(34,197,94,.15); color: #4ade80;
    font-size: 12px; letter-spacing: .08em; text-transform: uppercase;
    border: 1px solid rgba(34,197,94,.35);
  }
  h1 { margin: 14px 0 4px; font-size: 30px; letter-spacing: -.02em; }
  .sub { color: #94a3b8; font-size: 14px; margin-bottom: 22px; }
  .row {
    display: flex; justify-content: space-between; align-items: center;
    padding: 12px 14px; border-radius: 12px;
    background: rgba(2,6,23,.55); border: 1px solid rgba(148,163,184,.10);
    margin-bottom: 10px; font-size: 15px;
  }
  .row .k { color: #94a3b8; }
  .row .v { font-variant-numeric: tabular-nums; max-width: 60%%; text-align: right; word-break: break-all; }
  .v.mono { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 13px; }
  .hits { color: #38bdf8; font-weight: 600; }
  .host { color: #f59e0b; }
  .title { color: #a78bfa; }
  .time { color: #94a3b8; font-size: 12px; margin-top: 16px; text-align: right; }
  .pulse { width: 8px; height: 8px; border-radius: 50%%; background: #4ade80; display: inline-block; margin-right: 6px; box-shadow: 0 0 10px #4ade80; }
</style></head>
<body>
  <div class="card">
    <span class="badge"><span class="pulse"></span>healthy</span>
    <h1 class="title">%s</h1>
    <div class="sub">Load Balancer Lesson &middot; backend instance</div>
    <div class="row"><span class="k">Hits</span><span class="v hits">%d</span></div>
    <div class="row"><span class="k">Session</span><span class="v mono">%s</span></div>
    <div class="row"><span class="k">Host</span><span class="v host">%s</span></div>
    <div class="time">%s</div>
  </div>
</body></html>`, title, title, hits, short, host, now)
}

func main() {
	title := os.Getenv("SERVER_TITLE")
	if title == "" {
		title = "SERVER"
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	host, _ := os.Hostname()

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("session")
		session := ""
		if err == nil && c != nil {
			session = c.Value
		}
		if session == "" {
			session = newSessionID()
			http.SetCookie(w, &http.Cookie{
				Name:     "session",
				Value:    session,
				Path:     "/",
				HttpOnly: true,
				MaxAge:   86400,
				SameSite: http.SameSiteLaxMode,
			})
		}
		n := hits.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Server", title)
		w.Header().Set("X-Backend-Host", host)
		renderCard(w, title, session, host, n)
	})

	addr := ":" + port
	log.Printf("%s listening on %s (host=%s)", title, addr, host)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
