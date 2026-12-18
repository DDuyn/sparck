// Command library es la CLI de la biblioteca de documentación Markdown.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/DDuyn-ENC/library"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

const usage = `uso: library [-config library.yaml] <comando> [argumentos]

comandos:
  index             indexa las Fuentes configuradas
  search <consulta> busca texto en el índice
`

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("library", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", "library.yaml", "ruta del archivo de configuración")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}

	cmd := rest[0]
	if cmd != "index" && cmd != "search" {
		fmt.Fprintf(stderr, "comando desconocido %q\n\n%s", cmd, usage)
		return 2
	}
	query := strings.Join(rest[1:], " ")
	if cmd == "search" && strings.TrimSpace(query) == "" {
		fmt.Fprintln(stderr, "error: falta la consulta")
		return 2
	}

	cfg, err := library.LoadConfig(*cfgPath)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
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
	case "index":
		rep, err := lib.Index(ctx)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(stdout, "añadidos %d, modificados %d, borrados %d, sin cambios %d\n",
			rep.Added, rep.Modified, rep.Deleted, rep.Unchanged)
		for _, w := range rep.Warnings {
			fmt.Fprintln(stderr, "aviso:", w)
		}
	case "search":
		results, err := lib.Search(ctx, query)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		for _, r := range results {
			fmt.Fprintf(stdout, "%.3g  %s:%s\n", r.Score, r.Source, r.Path)
		}
		if len(results) == 0 {
			fmt.Fprintln(stderr, "sin resultados")
		}
	}
	return 0
}
