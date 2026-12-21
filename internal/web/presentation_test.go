package web

import (
	"strings"
	"testing"
)

func TestParsePresentationRejectsMalformedData(t *testing.T) {
	cases := map[string]struct{ data, want string }{
		"not json":      {`{`, "presentation"},
		"unknown field": {`{"a":{"name":"A","bogus":1}}`, "bogus"},
		"no name":       {`{"a":{"description":"x"}}`, `"a"`},
	}
	for name, c := range cases {
		_, err := parsePresentation([]byte(c.data))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to mention %q", name, err, c.want)
		}
	}
}

func TestEmbeddedPresentationCoversTheCatalogProviders(t *testing.T) {
	for _, id := range []string{"ollama", "openai", "other", "none"} {
		if providerPresentation[id].Name == "" {
			t.Errorf("no presentation for %s", id)
		}
	}
	if !providerPresentation["ollama"].Recommended || providerPresentation["openai"].Recommended {
		t.Error("only ollama is recommended")
	}
}
