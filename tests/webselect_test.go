package tests

import (
	"regexp"
	"strings"
	"testing"
)

var wrappedSelect = regexp.MustCompile(`<label>[^<]+ <span class="select"><select name="[a-z]+">(?:<option[^>]*>[^<]*</option>)+</select><svg class="icon"[^>]*><use href="#i-chevron"/></svg></span></label>`)

func TestEveryDropdownUsesTheSharedComponent(t *testing.T) {
	ask := newAskEnv(t, ollamaLibrarian(newChatAPI(t, "x")))

	for name, body := range map[string]string{
		"search filters": kitServer(t)("GET", "/").Body.String(),
		"ask page":       ask.do("GET", "/ask", nil),
	} {
		all, shared := strings.Count(body, "<select"), len(wrappedSelect.FindAllString(body, -1))
		if all == 0 || all != shared {
			t.Errorf("%s: %d dropdowns, %d use the shared component", name, all, shared)
		}
	}
}

func TestDropdownKeepsTheChosenOption(t *testing.T) {
	body := kitServer(t)("GET", "/search?q=zafiro&source=kit").Body.String()

	mustContain(t, body, `<option value="">Todas</option><option value="kit" selected>kit</option>`)
}
