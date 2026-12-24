package confluence

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return NewClient(&NewClientInput{
		site:             u.Host,
		siteScheme:       u.Scheme,
		publicSiteScheme: u.Scheme,
		user:             "user@example.com",
		token:            "s3cr3t-token",
	})
}

func TestClientSendsBasicAuth(t *testing.T) {
	t.Parallel()
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "user@example.com" || pass != "s3cr3t-token" {
			t.Errorf("unexpected basic auth: ok=%t user=%q", ok, user)
		}
		_, _ = w.Write([]byte(`{"id":"1"}`))
	})
	if strings.Contains(c.baseURL.String(), "s3cr3t-token") {
		t.Fatal("base URL contains the token")
	}
	var out Content
	if err := c.Get(context.Background(), "/rest/api/content/1", &out); err != nil {
		t.Fatal(err)
	}
}

func TestClientDoesNotSendCredentialsToOtherHosts(t *testing.T) {
	t.Parallel()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("credentials were sent to a different host")
		}
	}))
	t.Cleanup(other.Close)
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {})
	otherURL, _ := url.Parse(other.URL)
	// A scheme-relative path resolves to another host.
	if _, err := c.GetString(context.Background(), "//"+otherURL.Host+"/download"); err != nil {
		t.Fatal(err)
	}
}

func TestClientErrorOmitsRequestBodyAndCredentials(t *testing.T) {
	t.Parallel()
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"statusCode":400,"message":"title already exists"}`))
	})
	err := c.Post(context.Background(), "/rest/api/content", &Content{Title: "page", Body: &Body{Storage: &Storage{Value: "private-body"}}}, nil)
	if err == nil {
		t.Fatal("expected an error")
	}
	msg := err.Error()
	for _, want := range []string{"400", "POST /rest/api/content", "title already exists"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q does not contain %q", msg, want)
		}
	}
	for _, unwanted := range []string{"private-body", "s3cr3t-token"} {
		if strings.Contains(msg, unwanted) {
			t.Errorf("error %q contains %q", msg, unwanted)
		}
	}
}

func TestClientErrorIncludesRawBody(t *testing.T) {
	t.Parallel()
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("<html>upstream unavailable</html>" + strings.Repeat("x", 2*maxErrorBodyLen)))
	})
	err := c.Get(context.Background(), "/rest/api/content/1", nil)
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "upstream unavailable") || !strings.Contains(err.Error(), "(truncated)") {
		t.Errorf("unexpected error: %s", err)
	}
}

func TestResourceContentReadNotFoundRemovesFromState(t *testing.T) {
	t.Parallel()
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	d := schema.TestResourceDataRaw(t, resourceContent().Schema, map[string]interface{}{})
	d.SetId("123")
	if diags := resourceContentRead(context.Background(), d, c); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}
	if d.Id() != "" {
		t.Errorf("expected the resource to be removed from state, got ID %q", d.Id())
	}
}

func TestResourceContentErrorsKeepState(t *testing.T) {
	t.Parallel()
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
	})
	d := schema.TestResourceDataRaw(t, resourceContent().Schema, map[string]interface{}{
		"space": "SPACE",
		"title": "page",
		"body":  "body",
	})
	d.SetId("123")
	if err := d.Set("version", 1); err != nil {
		t.Fatal(err)
	}
	diags := resourceContentUpdate(context.Background(), d, c)
	if !diags.HasError() {
		t.Fatal("expected an error")
	}
	if !strings.Contains(diags[0].Summary, "123") {
		t.Errorf("error does not name the resource: %s", diags[0].Summary)
	}
	if d.Id() != "123" {
		t.Errorf("a failed update must keep the resource in state, got ID %q", d.Id())
	}
	if diags := resourceContentRead(context.Background(), d, c); !diags.HasError() {
		t.Fatal("expected an error")
	}
	if d.Id() != "123" {
		t.Errorf("a failed read must keep the resource in state, got ID %q", d.Id())
	}
}

func TestResourceContentFailedUpdateKeepsPriorValues(t *testing.T) {
	t.Parallel()
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
	})
	r := resourceContent()
	state := &terraform.InstanceState{
		ID: "123",
		Attributes: map[string]string{
			"id":      "123",
			"type":    "page",
			"space":   "SPACE",
			"title":   "page",
			"body":    "old body",
			"version": "1",
			"parent":  "",
		},
	}
	cfg := terraform.NewResourceConfigRaw(map[string]interface{}{
		"space": "SPACE",
		"title": "page",
		"body":  "new body",
	})
	diff, err := r.Diff(context.Background(), state, cfg, c)
	if err != nil {
		t.Fatal(err)
	}
	newState, diags := r.Apply(context.Background(), state, diff, c)
	if !diags.HasError() {
		t.Fatal("expected an error")
	}
	if newState == nil || newState.ID != "123" {
		t.Fatalf("a failed update must keep the resource in state, got %v", newState)
	}
	if got := newState.Attributes["body"]; got != "old body" {
		t.Errorf("a failed update must keep the prior body, got %q", got)
	}
}
