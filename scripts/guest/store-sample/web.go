package main

import (
	"fmt"
	"net/http"
	"os"
	"time"
)

func serveWeb(started time.Time, interval int, canRead bool) {
	if len(os.Args) > 1 {
		if len(os.Args) != 2 || os.Args[1] != "web" {
			os.Exit(1)
		}
		// docker exec runs this client as the service user. No redirects,
		// proxy environment, browser cookies or access to the guest network.
		req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:8080/", nil)
		res, err := (&http.Transport{DisableCompression: true}).RoundTrip(req)
		if err != nil || res.Write(os.Stdout) != nil {
			os.Exit(1)
		}
		res.Body.Close()
		os.Exit(0)
	}

	var name, label, color string
	policy := "default-src 'none'; style-src 'unsafe-inline'"
	switch os.Getuid() {
	case 61001:
		name, label, color = "Clock", "Server time · UTC", "#0b746b"
	case 61002:
		name, label, color = "Field reader", "Field notes · Read only", "#305eac"
		policy += "; frame-ancestors 'none'"
	default:
		return // Worker has a health probe only.
	}
	http.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		value := time.Now().UTC().Format("15:04:05")
		if name == "Field reader" {
			w.Header().Set("X-Frame-Options", "DENY")
			value = "Unavailable"
			if canRead {
				value = "Connected"
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", policy)
		fmt.Fprintf(w, page, name, color, name, label, value, int(time.Since(started).Seconds())/interval, interval)
	})
}

const page = `<!doctype html>
<html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s</title>
<style>
:root { --ink: %s; color-scheme: light; font: 16px/1.45 system-ui; color: #172433; background: #f2f5f8 }
body { margin: 0; padding: clamp(14px, 5vw, 36px) }
main { max-width: 32rem; margin: auto; background: white; border: 1px solid #dfe5eb; border-radius: 16px; overflow: hidden }
header { background: var(--ink); padding: 18px 24px; color: white; font-size: 1.15rem; font-weight: 600 }
section { padding: 24px }
strong { display: block; color: var(--ink); font-size: clamp(1.7rem, 8vw, 3.2rem); font-variant-numeric: tabular-nums }
p { color: #455566; margin: 0 }
label { display: block; margin-top: 24px; border-top: 1px solid #dfe5eb; padding-top: 18px }
input { display: block; box-sizing: border-box; width: 100%%; margin-top: 6px; font: inherit; border: 1px solid #b1becb; border-radius: 6px; padding: 8px }
</style>
<main><header>%s</header><section><p>%s</p><strong>%s</strong>
<p>%d ticks · %d s interval</p>
<label>Session note<input autocomplete="off"></label>
</section></main></html>`
