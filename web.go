package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"time"
)

// mermaidScript is the one-file build of Mermaid, which holds the ELK layout too.
// The browser loads it from jsDelivr, a public CDN that serves the files of the packages on npm,
// and runs it only if it matches the hash, so a changed copy of the file never runs.
const (
	mermaidScript    = "https://cdn.jsdelivr.net/npm/mermaid@12.3.0/dist/mermaid.min.js"
	mermaidIntegrity = "sha384-HHW54r639fK42Ip0coGF3mz8oSiGn0eEoWNTLs75X7H63pLSDBa0Tqs0RwGmLlXE"
)

// grace is how long the server waits, once no page is open, before it stops.
// A reload closes the page and opens it again, which takes less than that.
const grace = 10 * time.Second

var pageTemplate = template.Must(template.New("page").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<style>
  /* A terminal window: a charcoal title bar with a blue rule, square controls, monospace names.
     The colors are Tokyo Night and Tokyo Night Light; the bar is charcoal in both. */
  :root {
    color-scheme: light dark;
    --bg: light-dark(#e1e2e7, #1a1b26); --ink: light-dark(#343b58, #c0caf5); --mute: light-dark(#5c627d, #9099c4);
    --line: light-dark(#7c8199, #737aa2);
    --bar: #16161e; --bar-ink: #c0caf5; --bar-mute: #9099c4; --bar-line: #3b4261; --status: #7aa2f7; --stop: #f7768e;
    --mono: ui-monospace, "Cascadia Mono", "SF Mono", Menlo, Consolas, monospace;
    font: 14px/1.5 system-ui, -apple-system, "Segoe UI", sans-serif;
  }
  * { box-sizing: border-box; }
  body { margin: 0; height: 100vh; display: flex; flex-direction: column; background: var(--bg); color: var(--ink); }
  header { display: flex; align-items: center; gap: 16px; padding: 10px 20px; background: var(--bar); color: var(--bar-ink); border-bottom: 3px solid var(--status); }
  .title { flex: 1; display: flex; align-items: baseline; gap: 14px; min-width: 0; }
  h1 { font: 700 20px var(--mono); margin: 0; white-space: nowrap; }
  .title span { font: 13px var(--mono); color: var(--bar-mute); white-space: nowrap; }
  .title a { color: var(--status); text-decoration: none; }
  .title a:hover { text-decoration: underline; text-underline-offset: 3px; }
  #stopped { display: none; font: 13px var(--mono); color: var(--stop); }
  .controls { display: flex; }
  button, .controls a {
    font: 13px var(--mono); height: 30px; padding: 0 12px; display: inline-flex; align-items: center;
    cursor: pointer; text-decoration: none; color: var(--bar-ink); background: transparent;
    border: 2px solid var(--bar-line); border-radius: 0;
  }
  .controls > :not(:first-child) { margin-left: -2px; }
  button:hover, .controls a:hover { border-color: var(--status); position: relative; }
  .controls a[aria-current] { background: var(--status); border-color: var(--status); color: var(--bar); font-weight: 700; position: relative; }
  :focus-visible { outline: 2px solid var(--status); outline-offset: 2px; }
  main { flex: 1; position: relative; }
  #plan { position: absolute; inset: 0; overflow: hidden; cursor: grab; touch-action: none; user-select: none; -webkit-user-select: none; }
  #plan.dragging { cursor: grabbing; }
  #plan a { -webkit-user-drag: none; }
  #plan svg { position: absolute; left: 0; top: 0; transform-origin: 0 0; max-width: none; }
  .legend { position: absolute; left: 20px; bottom: 14px; display: flex; flex-wrap: wrap; gap: 6px 18px; font-size: 13px; color: var(--mute); pointer-events: none; }
  .legend span { display: inline-flex; align-items: center; gap: 8px; }
  .legend i { display: inline-block; width: 22px; height: 14px; border: 2px solid var(--line); }
  .legend i.waits { border-style: dashed; border-width: 1px; }
</style>
</head>
<body>
<header>
  <div class="title">
    <h1>{{.Title}}</h1>
    <span><a href="{{.URL}}" target="_blank" title="Open the project on GitHub">{{.Project}}</a>, read at {{.Read}}</span>
  </div>
  <span id="stopped">gh plan has stopped: run it again</span>
  <nav class="controls" aria-label="Issues">
    <a href="?"{{if not .All}} aria-current="page"{{end}}>Now and next</a>
    <a href="?all"{{if .All}} aria-current="page"{{end}}>Every issue</a>
  </nav>
  <div class="controls">
    <button id="fit" title="Fit the flowchart to the window">Fit</button>
    <button id="actual" title="Show the flowchart at its actual size">100%</button>
  </div>
  <div class="controls">
    <button id="reload" title="Read the project again" onclick="location.reload()">Reload</button>
  </div>
</header>
<main>
  <div id="plan"></div>
  <div class="legend">
    <span><i></i>No open issue blocks it</span>
    <span><i class="waits"></i>Waits on an open issue</span>
    <span>Scroll to zoom, drag to move</span>
  </div>
</main>
<script src="{{.Script}}" integrity="{{.Integrity}}" crossorigin="anonymous"></script>
<script>
  const plan = document.getElementById("plan");
  const dark = matchMedia("(prefers-color-scheme: dark)").matches;
  mermaid.initialize({ startOnLoad: false, securityLevel: "loose", theme: dark ? "dark" : "default", flowchart: { useMaxWidth: false } });
  mermaid.render("flowchart", {{.Flowchart}}).then(({ svg, bindFunctions }) => {
    plan.innerHTML = svg;
    bindFunctions?.(plan);
    view(plan.querySelector("svg"));
  });

  // view places the flowchart in the window: it fits the flowchart to the window, never above its actual size, and centers it.
  // The wheel, or a pinch on a touchpad, zooms around the pointer, and a drag moves the flowchart.
  function view(svg) {
    const box = svg.viewBox.baseVal;
    svg.setAttribute("width", box.width);
    svg.setAttribute("height", box.height);
    let scale = 1, x = 0, y = 0, fitted = true;
    const apply = () => { svg.style.transform = "translate(" + x + "px, " + y + "px) scale(" + scale + ")"; };
    const place = (s) => {
      const r = plan.getBoundingClientRect();
      scale = s;
      x = (r.width - box.width * scale) / 2;
      y = Math.max(0, (r.height - box.height * scale) / 2);
      apply();
    };
    const fit = () => {
      const r = plan.getBoundingClientRect();
      fitted = true;
      const margin = 24;
      place(Math.min(1, (r.width - 2 * margin) / box.width, (r.height - 2 * margin) / box.height));
    };
    fit();
    addEventListener("resize", () => { if (fitted) fit(); });
    document.getElementById("fit").onclick = fit;
    document.getElementById("actual").onclick = () => { fitted = false; place(1); };

    plan.addEventListener("wheel", (e) => {
      e.preventDefault();
      const r = plan.getBoundingClientRect();
      const px = e.clientX - r.left, py = e.clientY - r.top;
      const s = Math.min(4, Math.max(0.05, scale * Math.exp(-e.deltaY * 0.002)));
      x = px - (px - x) * s / scale;
      y = py - (py - y) * s / scale;
      scale = s;
      fitted = false;
      apply();
    }, { passive: false });

    // A press that moves more than a few pixels is a drag, and it does not open the link under the pointer.
    let drag = null, moved = false;
    plan.addEventListener("pointerdown", (e) => {
      e.preventDefault();
      drag = { x: e.clientX - x, y: e.clientY - y, startX: e.clientX, startY: e.clientY };
      moved = false;
    });
    plan.addEventListener("pointermove", (e) => {
      if (!drag) return;
      if (!moved && Math.hypot(e.clientX - drag.startX, e.clientY - drag.startY) < 4) return;
      if (!moved) { moved = true; plan.setPointerCapture(e.pointerId); plan.classList.add("dragging"); }
      x = e.clientX - drag.x;
      y = e.clientY - drag.y;
      fitted = false;
      apply();
    });
    const end = () => { drag = null; plan.classList.remove("dragging"); };
    plan.addEventListener("pointerup", end);
    plan.addEventListener("pointercancel", end);
    plan.addEventListener("click", (e) => { if (moved) { e.preventDefault(); e.stopPropagation(); moved = false; } }, true);
  }

  // The open connection tells gh plan that the page is open. When it closes, gh plan stops.
  new EventSource("open").onerror = (e) => {
    e.target.close();
    document.getElementById("stopped").style.display = "block";
  };
</script>
</body>
</html>
`))

// serveWeb serves the view as a page on this machine, opens it in the browser, and returns once no page has been open for the grace period.
// Each request for the page reads the project again.
func serveWeb(w io.Writer, p Project, all bool) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	token := make([]byte, 16)
	rand.Read(token)
	s := newWebServer(p, hex.EncodeToString(token), func(all bool) (View, error) {
		plan, err := load(p)
		return plan.View(p.Owner, all), err
	})
	srv := &http.Server{Handler: s}
	go srv.Serve(ln)
	defer srv.Close()

	url := fmt.Sprintf("http://localhost:%d/%s/", ln.Addr().(*net.TCPAddr).Port, s.token)
	if all {
		url += "?all"
	}
	fmt.Fprintf(w, "The plan is at %s\nClose the page, or press Ctrl-C, to stop.\n", url)
	if err := openBrowser(url); err != nil {
		fmt.Fprintf(w, "Open the address in a browser: %v\n", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	select {
	case <-ctx.Done():
	case <-s.done:
	}
	return nil
}

// webServer serves the page under a random token, so that other users and other sites cannot read it.
type webServer struct {
	project Project
	token   string
	read    func(all bool) (View, error)
	grace   time.Duration

	mu    sync.Mutex
	open  int
	once  sync.Once
	done  chan struct{}
	timer *time.Timer
}

func newWebServer(project Project, token string, read func(all bool) (View, error)) *webServer {
	return &webServer{project: project, token: token, read: read, grace: grace, done: make(chan struct{})}
}

func (s *webServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/" + s.token + "/":
		s.enter()
		defer s.leave()
		s.servePage(w, r)
	case "/" + s.token + "/open":
		s.enter()
		defer s.leave()
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, ": open\n\n")
		http.NewResponseController(w).Flush()
		select {
		case <-r.Context().Done():
		case <-s.done:
		}
	default:
		http.NotFound(w, r)
	}
}

func (s *webServer) servePage(w http.ResponseWriter, r *http.Request) {
	all := r.URL.Query().Has("all")
	v, err := s.read(all)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	pageTemplate.Execute(w, map[string]any{
		"Title":     cmp.Or(s.project.Title, s.project.String()),
		"Project":   s.project.String(),
		"URL":       s.project.URL,
		"Read":      time.Now().Format("15:04"),
		"All":       all,
		"Script":    mermaidScript,
		"Integrity": mermaidIntegrity,
		"Flowchart": v.flowchart(true),
	})
}

// enter counts a request that keeps the server running.
func (s *webServer) enter() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.open++
	if s.timer != nil {
		s.timer.Stop()
	}
}

// leave ends a request, and stops the server after the grace period if no other request has come by then.
func (s *webServer) leave() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.open--
	if s.open > 0 {
		return
	}
	s.timer = time.AfterFunc(s.grace, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.open == 0 {
			s.once.Do(func() { close(s.done) })
		}
	})
}

// openBrowser opens the address with the browser that gh uses: GH_BROWSER, then the browser setting of gh, then BROWSER, then the default browser of the system.
func openBrowser(url string) error {
	browser := os.Getenv("GH_BROWSER")
	if browser == "" {
		out, _ := gh("config", "get", "browser")
		browser = strings.TrimSpace(string(out))
	}
	if browser == "" {
		browser = os.Getenv("BROWSER")
	}
	var args []string
	switch {
	case browser != "":
		args = append(strings.Fields(browser), url)
	case runtime.GOOS == "darwin":
		args = []string{"open", url}
	case runtime.GOOS == "windows":
		args = []string{"rundll32", "url.dll,FileProtocolHandler", url}
	default:
		for _, name := range []string{"xdg-open", "wslview", "x-www-browser", "www-browser"} {
			if _, err := exec.LookPath(name); err == nil {
				args = []string{name, url}
				break
			}
		}
		if args == nil {
			return fmt.Errorf("no browser found; set the BROWSER environment variable")
		}
	}
	cmd := exec.Command(args[0], args[1:]...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
