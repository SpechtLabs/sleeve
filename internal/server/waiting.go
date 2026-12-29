package server

import (
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"sync/atomic"
)

// Waiting answers while sleeve reads the library for the first time, which can
// take an hour. Without it the browser shows an empty page, which looks broken.
type Waiting struct {
	ready       atomic.Pointer[http.Handler]
	done, total atomic.Int64
}

// Progress records how many songs are read.
func (w *Waiting) Progress(done, total int) {
	// Several workers report at once, so a smaller number can arrive last.
	for old := w.done.Load(); int64(done) > old && !w.done.CompareAndSwap(old, int64(done)); old = w.done.Load() {
	}
	w.total.Store(int64(total))
}

// Ready hands all further requests to the real page.
func (w *Waiting) Ready(h http.Handler) { w.ready.Store(&h) }

func (w *Waiting) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	if h := w.ready.Load(); h != nil {
		(*h).ServeHTTP(rw, r)
		return
	}
	done, total := w.done.Load(), w.total.Load()
	rw.Header().Set("Cache-Control", "no-store")
	if r.URL.Path == "/healthz" {
		_, _ = fmt.Fprintf(rw, "reading the library: %d of %d songs\n", done, total)
		return
	}
	rw.Header().Set("Retry-After", "5")
	if strings.HasPrefix(r.URL.Path, "/api/") {
		fail(rw, http.StatusServiceUnavailable, "sleeve is still reading your library.")
		return
	}
	rw.Header().Set("Content-Type", "text/html; charset=utf-8")
	rw.WriteHeader(http.StatusServiceUnavailable)
	_ = waitingPage.Execute(rw, struct{ Done, Total int64 }{done, total}) // the browser is gone if this fails
}

var waitingPage = template.Must(template.New("waiting").Parse(`<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<meta name="color-scheme" content="light dark">
<meta http-equiv="refresh" content="5">
<title>sleeve is reading your library</title>
<style>
:root { --paper: #fff; --well: #f1f2ef; --ink: #15181b; --edge: #81878c; --sticker: #f05a00 }
@media (prefers-color-scheme: dark) { :root { --paper: #17191c; --well: #212428; --ink: #f0f1ee; --edge: #7d8388; --sticker: #ff7a2e } }
body { margin: 0; min-height: 100svh; display: grid; place-content: center; background: var(--paper); color: var(--ink); font: 1rem/1.5 system-ui, sans-serif }
main { box-sizing: border-box; width: min(30rem, 100vw); padding: 2rem 1.5rem }
h1 { margin: 0 0 .75rem; font-size: 1.75rem; line-height: 1.15; text-wrap: balance }
p { margin: 0 0 1.5rem }
progress { appearance: none; display: block; width: 100%; height: .75rem; border: 1px solid var(--edge); background: var(--well) }
progress::-webkit-progress-bar { background: var(--well) }
progress::-webkit-progress-value { background: var(--sticker) }
progress::-moz-progress-bar { background: var(--sticker) }
.count { margin: .5rem 0 0; font-variant-numeric: tabular-nums }
</style>
<main>
<h1>Reading your library</h1>
<p>sleeve listens to every song once, to know its quality and its sound. It changes nothing. You can close this page; the work goes on.</p>
{{if .Total}}<progress aria-label="Songs read" value="{{.Done}}" max="{{.Total}}"></progress>
<p class="count">{{.Done}} of {{.Total}} songs</p>{{else}}<p class="count">Looking for songs…</p>{{end}}
</main>
</html>
`))
