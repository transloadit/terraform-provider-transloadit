package transloadit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	transloadit "github.com/transloadit/go-sdk"
)

func TestProviderSendsNameAndVersion(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Transloadit-Client")
		_, _ = w.Write([]byte(`{"ok":"TEMPLATE_FOUND"}`))
	}))
	defer server.Close()

	original := Version
	Version = "1.2.3"
	defer func() { Version = original }()

	meta, err := configureProvider(schema.TestResourceDataRaw(t, Provider().Schema, map[string]interface{}{
		"auth_key": "key", "auth_secret": "secret", "endpoint": server.URL,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := meta.(*transloadit.Client).GetTemplate(context.Background(), "id"); err != nil {
		t.Fatal(err)
	}

	if want := "terraform-provider-transloadit:1.2.3, go-sdk:" + transloadit.Version; got != want {
		t.Errorf("got client header %q, want %q", got, want)
	}
}
