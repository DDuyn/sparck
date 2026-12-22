package tests

import (
	"net/http"
	"strings"
	"testing"
)

func TestHomeShowsHeadlineTaglineAndASourceCardWithItsIcon(t *testing.T) {
	get := serve(t, openSpeckit(t))

	rec := get("GET", "/")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body,
		`<header class="home-hero">`,
		`<h1>Biblioteca</h1>`,
		`<p class="lede">tu biblioteca, con chispa</p>`,
		`<details class="card source-card" open><summary class="card-head"><h2>`+icon("source")+`kit</h2></summary>`,
	)
	mustNotContain(t, body, `<section class="source-card">`)
}

func TestHomeRecentDocumentsAreReadableRowsWithTypeBadgeAndDate(t *testing.T) {
	get := serve(t, openSpeckit(t))

	body := get("GET", "/").Body.String()
	section := body[strings.Index(body, `class="recent-docs"`):]

	mustContain(t, section,
		`<li class="recent-item">`,
		`<a class="recent-title" href="/doc/kit/`,
		`<span class="recent-meta">`,
		`<time datetime="`,
	)
}

func TestDocumentPageKeepsTocBacklinksAndMetadataInTheReadingLayout(t *testing.T) {
	get := serve(t, openFixture(t, "links"))

	body := get("GET", "/doc/links/b.md").Body.String()

	mustContain(t, body,
		`<main id="content" class="reading">`,
		`<article class="markdown-body">`,
		`<aside class="toc-wrap">`,
		`id="backlinks"`,
		`<p class="crumbs">`,
		icon("source"),
	)
}
