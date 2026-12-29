package login

import (
	"html/template"
	"net/http"
)

type page struct {
	Title, Text, Link string
}

// show answers with a page that works without a session.
func show(w http.ResponseWriter, status int, p page) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	_ = looks.Execute(w, p) // the browser is gone if this fails
}

var looks = template.Must(template.New("login").Parse(`<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<meta name="color-scheme" content="light dark">
<title>{{.Title}}, sleeve</title>
<style>
:root { --paper: #fff; --ink: #15181b }
@media (prefers-color-scheme: dark) { :root { --paper: #17191c; --ink: #f0f1ee } }
body { margin: 0; min-height: 100svh; display: grid; place-content: center; background: var(--paper); color: var(--ink); font: 1rem/1.5 system-ui, sans-serif }
main { box-sizing: border-box; width: min(30rem, 100vw); padding: 2rem 1.5rem }
h1 { margin: 0 0 .75rem; font-size: 1.75rem; line-height: 1.15; text-wrap: balance }
p { margin: 0 0 1.5rem; overflow-wrap: anywhere }
a { display: inline-block; padding: .625rem 1rem; background: var(--ink); color: var(--paper); font-weight: 600; text-decoration: none }
a:focus-visible { outline: 3px solid var(--ink); outline-offset: 3px }
</style>
<main>
<h1>{{.Title}}</h1>
<p>{{.Text}}</p>
<a href="` + StartPath + `">{{.Link}}</a>
</main>
</html>
`))
