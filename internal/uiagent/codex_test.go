package uiagent

import (
	"strings"
	"testing"
)

func TestCodexAccountProviderAvoidsUnsupportedTransports(t *testing.T) {
	b := Binding{Agent: "codex", Protocol: "responses", Port: 17890, Native: true}
	got, err := b.render(0, []byte("model = \"user-choice\"\n\n[features]\nsome_flag = true\nenable_request_compression = true # old\n\n[projects]\nnote = \"keep\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	for _, want := range []string{"model_provider = 'cover'", "base_url = \"http://127.0.0.1:17890/v1\"", "wire_api = 'responses'", "requires_openai_auth = true", "supports_websockets = false", "enable_request_compression = false", "some_flag = true", "note = \"keep\""} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in:\n%s", want, s)
		}
	}
	for _, forbidden := range []string{"openai_base_url", "experimental_bearer_token", "cover_local_", "enable_request_compression = true"} {
		if strings.Contains(s, forbidden) {
			t.Fatalf("unexpected %q in:\n%s", forbidden, s)
		}
	}
	if strings.Count(s, "[features]") != 1 {
		t.Fatalf("duplicated features table:\n%s", s)
	}
}

func TestCodexCompressionAddsFeaturesAndKeepsOneLineValues(t *testing.T) {
	for _, old := range []string{"[features]\nfoo = true\n", "[projects]\nnote = \"x\"\n"} {
		got, err := disableRequestCompression(old)
		if err != nil || strings.Count(got, "[features]") != 1 || !strings.Contains(got, "enable_request_compression = false") {
			t.Fatalf("bad merge %q: %v", got, err)
		}
	}
	if _, err := disableRequestCompression("features = { enable_request_compression = true }\n"); err == nil {
		t.Fatal("ambiguous inline table was accepted")
	}
}
