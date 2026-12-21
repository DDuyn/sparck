package tests

import (
	"net/http"
	"strings"
	"testing"

	"github.com/dduyn/sparck/internal/embedding"
	"github.com/dduyn/sparck/internal/library"
)

// catalogSections splits the catalog page into its «Recomendado» and «Otras opciones» halves.
func catalogSections(t *testing.T, body string) (recommended, others string) {
	t.Helper()
	i := strings.Index(body, "Otras opciones")
	if i < 0 || !strings.Contains(body, "Recomendado") {
		t.Fatalf("the catalog needs both sections:\n%s", body)
	}
	return body[:i], body[i:]
}

func TestTheCatalogRecommendsOllamaAndOffersTheRestAsOtherOptions(t *testing.T) {
	rec := newSettingsEnv(t).do("GET", "/settings/embeddings", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	recommended, others := catalogSections(t, rec.Body.String())
	mustContain(t, recommended, `href="/settings/embeddings/ollama"`)
	mustNotContain(t, recommended, `href="/settings/embeddings/openai"`, `href="/settings/embeddings/other"`, `href="/settings/embeddings/none"`)
	mustContain(t, others, `href="/settings/embeddings/openai"`, `href="/settings/embeddings/other"`, `href="/settings/embeddings/none"`)
	mustNotContain(t, others, `href="/settings/embeddings/ollama"`)
	mustContain(t, rec.Body.String(), "Otro compatible con OpenAI", "Solo texto", "Gratis", "Privado", "Necesita clave", "De pago", "Avanzado")
}

func TestEachCatalogCardHasItsLogoOrAGenericIcon(t *testing.T) {
	body := newSettingsEnv(t).do("GET", "/settings/embeddings", nil).Body.String()
	// Brand logos are monochrome symbols of the sprite, so they follow the theme.
	mustContain(t, body, `<symbol id="b-ollama"`, `<symbol id="b-openai"`)
	card := func(id string) string {
		i := strings.Index(body, `href="/settings/embeddings/`+id+`"`)
		if i < 0 {
			t.Fatalf("no card for %s", id)
		}
		return body[i:min(len(body), i+900)]
	}
	mustContain(t, card("ollama"), `href="#b-ollama"`)
	mustContain(t, card("openai"), `href="#b-openai"`)
	mustContain(t, card("other"), `href="#i-server"`)
	mustContain(t, card("none"), `href="#i-text"`)
}

func TestAProviderWithoutPresentationFallsBackToTheGenericIconAndItsId(t *testing.T) {
	saved := embedding.Catalog
	t.Cleanup(func() { embedding.Catalog = saved })
	embedding.Catalog = append(append([]embedding.Provider(nil), saved...), embedding.Provider{
		ID: "acme", Adapter: "openai", DefaultEndpoint: "https://acme.example/v1",
		AsksKey: true, KeyRequired: true, Credential: "acme", DefaultModel: "acme-embed",
	})
	body := newSettingsEnv(t).do("GET", "/settings/embeddings", nil).Body.String()
	_, others := catalogSections(t, body)
	mustContain(t, others, `href="/settings/embeddings/acme"`, `href="#i-plug"`, "acme")
}

func TestOnlyTheWorkingCurrentProviderCardIsMarkedConnected(t *testing.T) {
	api := ollamaAPI(t)
	lib, err := openProvider(t, library.EmbeddingsConfig{Provider: "ollama", Endpoint: api.URL, Model: "nomic"})
	if err != nil {
		t.Fatal(err)
	}
	mustIndex(t, lib)
	_ = lib.WaitEmbeddings(t.Context())
	body := serve(t, lib)("GET", "/settings/embeddings").Body.String()
	mustContain(t, body, "Conectado")
	mustNotContain(t, body, "Con problemas")
	if n := strings.Count(body, "Conectado"); n != 1 {
		t.Errorf("Conectado appears %d times, want only on the current Provider", n)
	}
}

func TestTheCurrentProviderCardSaysWhatFailsWithTheCatalogHelp(t *testing.T) {
	api := ollamaAPI(t)
	api.Close()
	lib, err := openProvider(t, library.EmbeddingsConfig{Provider: "ollama", Endpoint: api.URL, Model: "nomic"})
	if err != nil {
		t.Fatal(err)
	}
	mustIndex(t, lib)
	_ = lib.WaitEmbeddings(t.Context())
	body := serve(t, lib)("GET", "/settings/embeddings").Body.String()
	mustContain(t, body, "Con problemas", "Sin conexión con el Proveedor", "instálalo y arráncalo desde ollama.com")
	mustNotContain(t, body, "Conectado", api.URL)
}

func TestTextOnlyHasNoConnectionMark(t *testing.T) {
	body := newSettingsEnv(t).do("GET", "/settings/embeddings", nil).Body.String()
	mustNotContain(t, body, "Conectado", "Con problemas")
}
