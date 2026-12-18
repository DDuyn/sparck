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
	"os/signal"
	"strings"
	"time"

	"github.com/dduyn/sparck/internal/library"
	"github.com/dduyn/sparck/internal/web"
)

func main() {
	e := &env{Stdout: os.Stdout, Stderr: os.Stderr}
	e.Serve = e.serve
	os.Exit(e.run(os.Args[1:]))
}

// env reúne lo que la CLI toma del entorno, para poder sustituirlo en los tests.
type env struct {
	WorkDir string // carpeta actual; vacío = "."
	UserDir string // carpeta de usuario de Sparck; vacío = os.UserConfigDir()/sparck
	Stdout  io.Writer
	Stderr  io.Writer
	// Serve indexa y sirve la web en addr hasta que se cancela ctx.
	Serve func(ctx context.Context, lib *library.Library, addr string) error
}

const noSourcesMsg = "no hay carpetas configuradas; ejecuta `sparck serve` para configurarlas desde el navegador"

const usage = `uso: sparck [-config sparck.yaml] [comando] [argumentos]

sin comando equivale a serve.

comandos:
  serve                          indexa y sirve la biblioteca en el navegador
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
	if err := fs.Parse(args); err != nil {
		return 2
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

	cfg, _, err := library.FindConfig(library.ConfigSearch{Explicit: *cfgPath, WorkDir: e.WorkDir, UserDir: e.UserDir})
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	if len(cfg.Sources) == 0 && cmd != "serve" {
		fmt.Fprintln(stderr, "error:", noSourcesMsg)
		return 1
	}
	lib, err := library.Open(cfg)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	defer lib.Close()
	ctx := context.Background()

	switch cmd {
	case "serve":
		if err := e.Serve(ctx, lib, cfg.Server.Addr); err != nil {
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
	handler, err := web.New(lib)
	if err != nil {
		return err
	}
	// Escuchar antes de anunciar la URL: si el puerto está ocupado, falla aquí.
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	fmt.Fprintf(stdout, "escuchando en http://%s (Ctrl+C para salir)\n", ln.Addr())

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
