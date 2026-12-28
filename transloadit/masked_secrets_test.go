package transloadit

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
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
		"empty value does not hide a stored secret": {
			`{"key":"k","secret":""}`, `{"key":"k","secret":"********"}`, `{"key":"k","secret":"********"}`,
		},
		"null does not hide a stored secret": {
			`{"key":"k","secret":null}`, `{"key":"k","secret":"********"}`, `{"key":"k","secret":"********"}`,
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

// Terraform saves the planned values when an update fails, unless the provider says otherwise.
// A masked refresh would then keep a secret the API never accepted, and no plan would retry it.
func TestTemplateCredentialFailedUpdateIsRetried(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPut {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"REJECTED","message":"rejected"}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":"TEMPLATE_CREDENTIALS_FOUND","credential":{"id":"id","name":"name","type":"s3","content":{"key":"k","secret":"********"}}}`))
	}))
	defer server.Close()

	options := transloadit.DefaultConfig
	options.Endpoint = server.URL
	options.AuthKey = "key"
	options.AuthSecret = "secret"
	client := transloadit.NewClient(options)

	const oldContent = `{"key":"k","secret":"old"}`
	const newContent = `{"key":"k","secret":"new"}`
	resource := resourceTemplateCredential()
	state := &terraform.InstanceState{ID: "id", Attributes: map[string]string{
		"id": "id", "name": "name", "type": "s3", "content": oldContent,
	}}
	config := terraform.NewResourceConfigRaw(map[string]interface{}{
		"name": "name", "type": "s3", "content": newContent,
	})
	ctx := context.Background()

	diff, err := resource.Diff(ctx, state, config, &client)
	if err != nil {
		t.Fatal(err)
	}
	state, diags := resource.Apply(ctx, state, diff, &client)
	if !diags.HasError() {
		t.Fatal("expected the update to fail")
	}
	state, diags = resource.RefreshWithoutUpgrade(ctx, state, &client)
	if diags.HasError() {
		t.Fatal(diags)
	}
	if equal, err := AreEqualJSON(state.Attributes["content"], oldContent); err != nil || !equal {
		t.Errorf("state holds %s, want %s (%v)", state.Attributes["content"], oldContent, err)
	}
	diff, err = resource.Diff(ctx, state, config, &client)
	if err != nil {
		t.Fatal(err)
	}
	if diff == nil || diff.Attributes["content"] == nil {
		t.Error("the next plan does not retry the rejected secret")
	}
}

// A secret may have been rotated outside of Terraform, which a masked refresh cannot see.
// Sending the content along with a new name would silently undo that.
func TestTemplateCredentialRenameLeavesContentAlone(t *testing.T) {
	var sent map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.Unmarshal([]byte(r.FormValue("params")), &sent); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":"TEMPLATE_CREDENTIALS_UPDATED"}`))
	}))
	defer server.Close()

	options := transloadit.DefaultConfig
	options.Endpoint = server.URL
	options.AuthKey = "key"
	options.AuthSecret = "secret"
	client := transloadit.NewClient(options)

	resource := resourceTemplateCredential()
	state := &terraform.InstanceState{ID: "id", Attributes: map[string]string{
		"id": "id", "name": "old", "type": "s3", "content": `{"key":"k","secret":"s"}`,
	}}
	ctx := context.Background()
	for _, tt := range []struct {
		name, content string
		sendsContent  bool
	}{
		// Only the formatting of the content differs here.
		{"renamed", `{ "secret": "s", "key": "k" }`, false},
		{"renamed", `{"key":"k","secret":"new"}`, true},
	} {
		sent = nil
		config := terraform.NewResourceConfigRaw(map[string]interface{}{
			"name": tt.name, "type": "s3", "content": tt.content,
		})
		diff, err := resource.Diff(ctx, state, config, &client)
		if err != nil {
			t.Fatal(err)
		}
		if _, diags := resource.Apply(ctx, state, diff, &client); diags.HasError() {
			t.Fatal(diags)
		}
		if sent["name"] != tt.name || (sent["content"] != nil) != tt.sendsContent {
			t.Errorf("%s: sent name %v and content %v", tt.content, sent["name"], sent["content"])
		}
	}
}
