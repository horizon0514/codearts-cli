package cmd_test

import (
	"testing"

	"github.com/horizon0514/codearts-cli/cmd"
)

func TestParseAPIPath(t *testing.T) {
	path, query, err := cmd.ParseAPIPath("/v4/test?existing=a", []string{"search=feature/x", "tag=a", "tag=b"})
	if err != nil {
		t.Fatalf("ParseAPIPath() error: %v", err)
	}
	if path != "/v4/test" {
		t.Errorf("path = %q", path)
	}
	if query.Get("existing") != "a" || query.Get("search") != "feature/x" || len(query["tag"]) != 2 {
		t.Errorf("query = %v", query)
	}
}

func TestParseAPIPath_Invalid(t *testing.T) {
	for _, path := range []string{"https://example.com/keys", "//example.com/keys", "relative/path", "/v4/../keys"} {
		if _, _, err := cmd.ParseAPIPath(path, nil); err == nil {
			t.Errorf("ParseAPIPath(%q) should fail", path)
		}
	}
	if _, _, err := cmd.ParseAPIPath("/v4/test", []string{"missing-value"}); err == nil {
		t.Error("invalid --query should fail")
	}
}
