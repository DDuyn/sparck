// Command sparck es la CLI de Sparck, la biblioteca de documentación Markdown.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"time"

	"github.com/dduyn/sparck/internal/folderpicker"
	"github.com/dduyn/sparck/internal/library"
	"github.com/dduyn/sparck/internal/version"
	"github.com/dduyn/sparck/internal/web"
)

func main() {
	e := &env{Stdout: os.Stdout, Stderr: os.Stderr}
	e.Open = openBrowser
	os.Exit(e.run(os.Args[1:]))
}

// env reúne lo que la CLI toma del entorno, para poder sustituirlo en los tests.
type env struct {
	WorkDir string // carpeta actual; vacío = "."
	UserDir string // carpeta de usuario de Sparck; vacío = os.UserConfigDir()/sparck
	Stdout  io.Writer
	Stderr  io.Writer
	// Serve indexa y sirve la web en addr hasta que se cancela ctx; nil = el real.
	Serve func(ctx context.Context, lib *library.Library, addr string) error
	// Open abre url en el navegador; se sustituye en los tests.
	Open func(url string) error
	// Ctx termina el servidor al cancelarse; nil = solo Ctrl+C.
	Ctx    context.Context
	NoOpen bool // serve -no-open
	// Picker es el selector de carpetas de la web; nil = el del sistema.
	Picker web.FolderPicker

	configFile library.ConfigFile // archivo de configuración resuelto; lo guardan los formularios web
}

const noSourcesMsg = "no hay carpetas configuradas; ejecuta `sparck serve` para configurarlas desde el navegador"

const usage = `uso: sparck [-config sparck.yaml] [comando] [argumentos]

sin comando equivale a serve.

comandos:
  serve [-no-open]               indexa y sirve la biblioteca en el navegador
  index                          indexa las Fuentes configuradas
  search [filtros] <consulta>    busca texto en el índice

filtros de search:
  -source <nombre>   solo esa Fuente
  -type <tipo>       solo ese Tipo (constitution, spec, plan, tasks, skill, doc...)
  -spec <id>         solo los documentos de esa spec (p. ej. 001)
`

func (e *env) run(args []string) int {
	stdout, stderr := e.Stdout, e.Stderr
	fs := flag.NewFlagSet("sparck", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", "", "ruta del archivo de configuración (por defecto: sparck.yaml en la carpeta actual o en la de usuario)")
	showVersion := fs.Bool("version", false, "muestra la versión y termina")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, "sparck", version.Version)
		return 0
	}
	rest := fs.Args()
	cmd := "serve"
	if len(rest) > 0 {
		cmd = rest[0]
		rest = rest[1:]
	}
	if cmd != "index" && cmd != "search" && cmd != "serve" {
		fmt.Fprintf(stderr, "comando desconocido %q\n\n%s", cmd, usage)
		return 2
	}
	if cmd == "serve" {
		sf := flag.NewFlagSet("serve", flag.ContinueOnError)
		sf.SetOutput(stderr)
		sf.BoolVar(&e.NoOpen, "no-open", false, "no abrir el navegador al arrancar")
		if err := sf.Parse(rest); err != nil {
			return 2
		}
	}
	var query string
	var filters []library.Filter
	if cmd == "search" {
		sf := flag.NewFlagSet("search", flag.ContinueOnError)
		sf.SetOutput(stderr)
		src := sf.String("source", "", "solo esa Fuente")
		typ := sf.String("type", "", "solo ese Tipo")
		spec := sf.String("spec", "", "solo esa spec")
		if err := sf.Parse(rest); err != nil {
			return 2
		}
		query = strings.Join(sf.Args(), " ")
		if strings.TrimSpace(query) == "" {
			fmt.Fprintln(stderr, "error: falta la consulta")
			return 2
		}
		if *src != "" {
			filters = append(filters, library.Source(*src))
		}
		if *typ != "" {
			filters = append(filters, library.OfType(*typ))
		}
		if *spec != "" {
			filters = append(filters, library.Spec(*spec))
		}
	}

	userDir, err := library.ResolveUserDir(e.UserDir)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	cfg, file, err := library.FindConfig(library.ConfigSearch{Explicit: *cfgPath, WorkDir: e.WorkDir, UserDir: userDir})
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	e.configFile = file
	if cmd == "serve" && !file.Exists && *cfgPath != "" {
		fmt.Fprintf(stderr, "configuración nueva en %s (se creará al guardar)\n", file.Path)
	}
	if len(cfg.Sources) == 0 && cmd != "serve" {
		fmt.Fprintln(stderr, "error:", noSourcesMsg)
		return 1
	}
	lib, err := library.Open(cfg, library.WithCredentialsFile(library.CredentialsPath(userDir)))
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	defer lib.Close()
	ctx := e.Ctx
	if ctx == nil {
		ctx = context.Background()
	}

	switch cmd {
	case "serve":
		serve := e.Serve
		if serve == nil {
			serve = e.serve
		}
		if err := serve(ctx, lib, cfg.Server.Addr); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
	case "index":
		rep, err := lib.Index(ctx)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		printReport(stdout, stderr, rep)
		waitForEmbeddings(ctx, lib, stdout, stderr)
	case "search":
		results, err := lib.Search(ctx, query, filters...)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		for _, r := range results {
			where := r.Source + ":" + r.Path
			if r.Anchor != "" {
				where += "#" + r.Anchor
			}
			fmt.Fprintf(stdout, "%.3g  [%s] %s  (%s)\n", r.Score, r.Type, r.Title, where)
			if r.Breadcrumb != "" {
				fmt.Fprintf(stdout, "      %s\n", r.Breadcrumb)
			}
			if s := renderSnippet(r.Snippet); s != "" {
				fmt.Fprintf(stdout, "      %s\n", s)
			}
		}
		if len(results) == 0 {
			fmt.Fprintln(stderr, "sin resultados")
		}
	}
	return 0
}

// renderSnippet pone el snippet en una línea y marca las coincidencias entre
// corchetes.
func renderSnippet(spans []library.Span) string {
	var b strings.Builder
	for _, s := range spans {
		if s.Match {
			b.WriteString("[" + s.Text + "]")
		} else {
			b.WriteString(s.Text)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func printReport(stdout, stderr io.Writer, rep library.IndexReport) {
	fmt.Fprintf(stdout, "añadidos %d, modificados %d, borrados %d, sin cambios %d\n",
		rep.Added, rep.Modified, rep.Deleted, rep.Unchanged)
	for _, w := range rep.Warnings {
		fmt.Fprintln(stderr, "aviso:", w)
	}
}

// waitForEmbeddings espera a que se calculen los embeddings pendientes, si hay
// Proveedor: `sparck index` no debe terminar dejando la búsqueda semántica a
// medias. Un fallo del Proveedor es un aviso, no un error: el índice de texto
// ya está listo y lo pendiente se reintenta en el siguiente `index`.
func waitForEmbeddings(ctx context.Context, lib *library.Library, stdout, stderr io.Writer) {
	st, err := lib.Status(ctx)
	if err != nil || !st.Embeddings.Enabled || st.Embeddings.Pending == 0 {
		return
	}
	fmt.Fprintf(stdout, "calculando %d embeddings (modelo %s)…\n", st.Embeddings.Pending, st.Embeddings.Model)
	if err := lib.WaitEmbeddings(ctx); err != nil {
		fmt.Fprintln(stderr, "aviso:", err)
		return
	}
	fmt.Fprintln(stdout, "embeddings listos")
}

// serve indexa las Fuentes y sirve la web en addr hasta que el proceso recibe
// Ctrl+C, también durante la indexación inicial.
func (e *env) serve(ctx context.Context, lib *library.Library, addr string) error {
	stdout, stderr := e.Stdout, e.Stderr
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()

	// Escuchar antes de indexar: si la dirección está ocupada, falla ya.
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		url := browserURL(addr)
		if isSparck(url) {
			fmt.Fprintf(stdout, "Sparck ya está en marcha en %s\n", url)
			e.openBrowser(url)
			return nil
		}
		return fmt.Errorf("la dirección %s está ocupada por otro programa; cambia server.addr en sparck.yaml: %w", addr, err)
	}
	defer ln.Close()

	rep, err := lib.Index(ctx)
	if err != nil {
		return err
	}
	printReport(stdout, stderr, rep)
	if st, err := lib.Status(ctx); err == nil && st.Embeddings.Enabled && st.Embeddings.Pending > 0 {
		fmt.Fprintf(stdout, "calculando %d embeddings en segundo plano (modelo %s)\n", st.Embeddings.Pending, st.Embeddings.Model)
	}

	if err := lib.Watch(ctx); err != nil {
		return err
	}
	picker := e.Picker
	if picker == nil {
		picker = folderpicker.New()
	}
	handler, err := web.New(lib, ln.Addr().String(), web.WithConfigFile(e.configFile), web.WithFolderPicker(picker))
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	url := browserURL(ln.Addr().String())
	fmt.Fprintf(stdout, "escuchando en %s (Ctrl+C para salir)\n", url)
	if !e.NoOpen {
		e.openBrowser(url)
	}

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// openBrowser abre url; si falla, solo avisa.
func (e *env) openBrowser(url string) {
	if e.Open == nil {
		return
	}
	if err := e.Open(url); err != nil {
		fmt.Fprintf(e.Stderr, "aviso: no se pudo abrir el navegador (%v); abre %s a mano\n", err, url)
	}
}

// browserURL convierte una dirección de escucha en una URL que el navegador
// pueda abrir.
func browserURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// isSparck dice si hay otra instancia de Sparck respondiendo en url.
func isSparck(url string) bool {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(url + "/status")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.Header.Get("X-Sparck") != ""
}

// openBrowser abre url con el navegador predeterminado del sistema.
func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // recoge el proceso; no importa su resultado
	return nil
}
