package kanban

import "testing"

func TestIsAllowedDrawMyMapEmbedURL_EmbedHostsEnv(t *testing.T) {
	t.Setenv("DRAW_MY_MAP_EMBED_HOSTS", "")
	if !isAllowedDrawMyMapEmbedURL("https://draw-my-map.example/share/a") {
		t.Fatal("default host should allow")
	}
	t.Setenv("DRAW_MY_MAP_EMBED_HOSTS", "prod.maps.example, other.example:443")
	if isAllowedDrawMyMapEmbedURL("https://draw-my-map.example/share/a") {
		t.Fatal("default replaced; old host must fail")
	}
	if !isAllowedDrawMyMapEmbedURL("https://prod.maps.example/share/a") {
		t.Fatal("env host should allow")
	}
	if !isAllowedDrawMyMapEmbedURL("https://other.example/share/a") {
		t.Fatal("env host with port in allowlist should match bare host")
	}
	t.Setenv("DRAW_MY_MAP_EMBED_HOSTS", "   ")
	if !isAllowedDrawMyMapEmbedURL("https://draw-my-map.example/share/a") {
		t.Fatal("whitespace-only env should fall back to default")
	}
}

func TestNormalizeDrawMyMapEmbedHostIPv6(t *testing.T) {
	if got := normalizeDrawMyMapEmbedHost("[::1]:443"); got != "::1" {
		t.Fatalf("got %q", got)
	}
	if got := normalizeDrawMyMapEmbedHost("draw-my-map.example:443"); got != "draw-my-map.example" {
		t.Fatalf("got %q", got)
	}
}
