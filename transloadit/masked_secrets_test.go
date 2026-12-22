package transloadit

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	transloadit "github.com/transloadit/go-sdk"
)

// readCredential refreshes a Template Credential whose state holds stateContent, while the API
// returns apiContent. It returns the refreshed content.
func readCredential(t *testing.T, stateContent, apiContent string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"ok": "TEMPLATE_CREDENTIALS_FOUND",
			"credential": map[string]interface{}{
				"id": "id", "name": "name", "type": "s3", "content": json.RawMessage(apiContent),
			},
		})
	}))
	defer server.Close()

	options := transloadit.DefaultConfig
	options.Endpoint = server.URL
	options.AuthKey = "key"
	options.AuthSecret = "secret"
	client := transloadit.NewClient(options)

	d := schema.TestResourceDataRaw(t, resourceTemplateCredential().Schema, map[string]interface{}{
		"name": "name", "type": "s3", "content": stateContent,
	})
	d.SetId("id")
	if err := resourceTemplateCredentialRead(d, &client); err != nil {
		t.Fatal(err)
	}
	return d.Get("content").(string)
}

func TestTemplateCredentialReadKeepsMaskedSecrets(t *testing.T) {
	for name, tt := range map[string]struct{ state, api, want string }{
		"masked secret keeps the known value": {
			`{"key":"k","secret":"real"}`, `{"key":"k","secret":"********"}`, `{"key":"k","secret":"real"}`,
		},
		"visible remote changes still show": {
			`{"key":"k","secret":"real"}`, `{"key":"changed","secret":"********"}`, `{"key":"changed","secret":"real"}`,
		},
		"unmasked remote values win": {
			`{"key":"k","secret":"real"}`, `{"key":"k","secret":"new"}`, `{"key":"k","secret":"new"}`,
		},
		"fields removed remotely stay removed": {
			`{"key":"k","secret":"real"}`, `{"key":"k"}`, `{"key":"k"}`,
		},
		"masked field missing from state stays masked": {
			`{"key":"k"}`, `{"key":"k","secret":"********"}`, `{"key":"k","secret":"********"}`,
		},
		"import has no known value": {
			``, `{"key":"k","secret":"********"}`, `{"key":"k","secret":"********"}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := readCredential(t, tt.state, tt.api)
			if equal, err := AreEqualJSON(got, tt.want); err != nil || !equal {
				t.Errorf("got %s, want %s (%v)", got, tt.want, err)
			}
		})
	}
}
