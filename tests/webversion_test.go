package tests

import (
	"testing"

	"github.com/dduyn/sparck/internal/version"
)

func TestPagesShowTheVersionInTheFooter(t *testing.T) {
	old := version.Version
	version.Version = "v9.8.7"
	t.Cleanup(func() { version.Version = old })
	get := kitServer(t)

	for _, path := range []string{"/", "/specs", "/settings"} {
		mustContain(t, get("GET", path).Body.String(), `class="version"`, "v9.8.7")
	}
}
