package tests

import (
	"testing"
)

func TestStatusIdentifiesTheServerAsSparck(t *testing.T) {
	rec := serve(t, openBasic(t))("GET", "/status")

	if rec.Header().Get("X-Sparck") == "" {
		t.Error("/status should carry X-Sparck so a second instance can recognise it")
	}
}
