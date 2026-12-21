package tests

import (
	"strings"
	"testing"

	"github.com/dduyn/sparck/internal/embedding"
)

func TestParseCatalogRejectsMalformedData(t *testing.T) {
	cases := map[string]struct{ data, want string }{
		"not json":        {`[{`, "catalog"},
		"unknown field":   {`[{"id":"a","adapter":"openai","bogus":1}]`, "bogus"},
		"missing id":      {`[{"adapter":"openai"}]`, "id"},
		"missing adapter": {`[{"id":"a"}]`, "adapter"},
		"duplicate id":    {`[{"id":"a","adapter":"none"},{"id":"a","adapter":"none"}]`, "duplicate"},
		"unknown cause":   {`[{"id":"a","adapter":"none","help":{"weird":"x"}}]`, "weird"},
	}
	for name, c := range cases {
		_, err := embedding.ParseCatalog([]byte(c.data))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to mention %q", name, err, c.want)
		}
	}
}

func TestTheEmbeddedCatalogHasTheFourProvidersInOrder(t *testing.T) {
	var ids []string
	for _, p := range embedding.Catalog {
		ids = append(ids, p.ID)
	}
	if got := strings.Join(ids, ","); got != "none,openai,ollama,other" {
		t.Errorf("ids = %s", got)
	}
	o, _ := embedding.Lookup("openai")
	if o.DefaultEndpoint != embedding.OpenAIEndpoint {
		t.Errorf("openai endpoint = %q, want the adapter constant", o.DefaultEndpoint)
	}
	ol, _ := embedding.Lookup("ollama")
	if ol.DefaultEndpoint != embedding.OllamaEndpoint || !ol.Fallback || ol.HelpFor(embedding.CauseModelNotFound, "m") == "" {
		t.Errorf("ollama = %+v", ol)
	}
}
