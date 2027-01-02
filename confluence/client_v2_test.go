package confluence

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func testClientV2(t *testing.T, handler http.HandlerFunc) *Client {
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
		apiVersion:       "v2",
	})
}

func TestNewClientPicksAPIVersion(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		site, version string
		wantV2        bool
	}{
		{"example.atlassian.net", "", true},
		{"example.atlassian.net", "v1", false},
		{"confluence.example.com", "", false},
		{"confluence.example.com", "v2", true},
	} {
		c := NewClient(&NewClientInput{site: tc.site, apiVersion: tc.version})
		if c.v2 != tc.wantV2 {
			t.Errorf("site %q, api_version %q: v2 = %t, want %t", tc.site, tc.version, c.v2, tc.wantV2)
		}
	}
}

// fakeV2 is an in-memory Confluence Cloud v2 API with one space.
type fakeV2 struct {
	t        *testing.T
	mu       sync.Mutex
	pages    map[string]map[string]interface{}
	requests []string
}

func (f *fakeV2) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.RequestURI())
	write := func(v interface{}) { _ = json.NewEncoder(w).Encode(v) }
	switch {
	case r.Method == "GET" && r.URL.Path == "/api/v2/spaces":
		if r.URL.Query().Get("keys") != "SPC" {
			write(map[string]interface{}{"results": []interface{}{}})
			return
		}
		write(map[string]interface{}{"results": []interface{}{map[string]string{"id": "42", "key": "SPC"}}})
	case r.Method == "GET" && r.URL.Path == "/api/v2/spaces/42":
		write(map[string]string{"id": "42", "key": "SPC"})
	case r.Method == "POST" && r.URL.Path == "/api/v2/pages":
		var req map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			f.t.Error(err)
		}
		if req["spaceId"] != "42" {
			f.t.Errorf("create sent spaceId %v, want 42", req["spaceId"])
		}
		body := req["body"].(map[string]interface{})
		if body["representation"] != "storage" {
			f.t.Errorf("create sent representation %v", body["representation"])
		}
		f.pages["100"] = map[string]interface{}{
			"id": "100", "status": "current", "title": req["title"], "spaceId": "42",
			"parentId": req["parentId"], "version": map[string]int{"number": 1},
			"body": map[string]interface{}{"storage": body},
		}
		write(f.pages["100"])
	case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/v2/pages/"):
		id := strings.TrimPrefix(r.URL.Path, "/api/v2/pages/")
		page, ok := f.pages[id]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			write(map[string]interface{}{"errors": []map[string]interface{}{{"status": 404, "code": "NOT_FOUND", "title": "Not Found", "detail": nil}}})
			return
		}
		if r.URL.Query().Get("body-format") != "storage" {
			f.t.Errorf("read did not ask for the storage body: %s", r.URL.RawQuery)
		}
		page["_links"] = map[string]string{"webui": "/spaces/SPC/pages/" + id + "/Title"}
		write(page)
	case r.Method == "PUT" && strings.HasPrefix(r.URL.Path, "/api/v2/pages/"):
		id := strings.TrimPrefix(r.URL.Path, "/api/v2/pages/")
		var req map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			f.t.Error(err)
		}
		page := f.pages[id]
		current := page["version"].(map[string]int)["number"]
		version := int(req["version"].(map[string]interface{})["number"].(float64))
		if version != current+1 || req["id"] != id || req["status"] != "current" {
			f.t.Errorf("unexpected update request: %v", req)
		}
		page["title"] = req["title"]
		page["body"] = map[string]interface{}{"storage": req["body"]}
		page["version"] = map[string]int{"number": version}
		write(page)
	case r.Method == "DELETE" && strings.HasPrefix(r.URL.Path, "/api/v2/pages/"):
		delete(f.pages, strings.TrimPrefix(r.URL.Path, "/api/v2/pages/"))
		w.WriteHeader(http.StatusNoContent)
	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusTeapot)
	}
}

func TestResourceContentV2Lifecycle(t *testing.T) {
	t.Parallel()
	f := &fakeV2{t: t, pages: map[string]map[string]interface{}{}}
	c := testClientV2(t, f.handle)
	ctx := context.Background()

	d := schema.TestResourceDataRaw(t, resourceContent().Schema, map[string]interface{}{
		"space":  "SPC",
		"title":  "Page",
		"body":   "<p>one</p>",
		"parent": "7",
	})
	if diags := resourceContentCreate(ctx, d, c); diags.HasError() {
		t.Fatalf("create: %v", diags)
	}
	want := map[string]interface{}{"space": "SPC", "parent": "7", "type": "page", "version": 1, "body": "<p>one</p>", "title": "Page"}
	for k, v := range want {
		if got := d.Get(k); got != v {
			t.Errorf("%s = %v, want %v", k, got, v)
		}
	}
	if d.Id() != "100" {
		t.Errorf("id = %q", d.Id())
	}
	if url := d.Get("url").(string); !strings.HasSuffix(url, "/spaces/SPC/pages/100/Title") {
		t.Errorf("url = %q", url)
	}

	if err := d.Set("body", "<p>two</p>"); err != nil {
		t.Fatal(err)
	}
	if diags := resourceContentUpdate(ctx, d, c); diags.HasError() {
		t.Fatalf("update: %v", diags)
	}
	if d.Get("version") != 2 || d.Get("body") != "<p>two</p>" {
		t.Errorf("after update: version %v body %v", d.Get("version"), d.Get("body"))
	}

	if diags := resourceContentDelete(ctx, d, c); diags.HasError() {
		t.Fatalf("delete: %v", diags)
	}
	// The space lookups are cached: one by key, none by ID after that.
	spaceLookups := 0
	for _, r := range f.requests {
		if strings.Contains(r, "/spaces") {
			spaceLookups++
		}
	}
	if spaceLookups != 1 {
		t.Errorf("expected one space lookup, got %d: %v", spaceLookups, f.requests)
	}
}

func TestResourceContentV2UnknownSpace(t *testing.T) {
	t.Parallel()
	f := &fakeV2{t: t, pages: map[string]map[string]interface{}{}}
	c := testClientV2(t, f.handle)
	d := schema.TestResourceDataRaw(t, resourceContent().Schema, map[string]interface{}{
		"space": "NOPE", "title": "Page", "body": "x",
	})
	diags := resourceContentCreate(context.Background(), d, c)
	if !diags.HasError() || !strings.Contains(diags[0].Summary, `space "NOPE" not found`) {
		t.Fatalf("unexpected result: %v", diags)
	}
}

func TestGetContentV2FallsBackToBlogPost(t *testing.T) {
	t.Parallel()
	c := testClientV2(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/pages/5":
			w.WriteHeader(http.StatusNotFound)
		case "/api/v2/blogposts/5":
			_, _ = w.Write([]byte(`{"id":"5","status":"current","title":"Blog","spaceId":"42","version":{"number":3},"body":{"storage":{"value":"b","representation":"storage"}}}`))
		case "/api/v2/spaces/42":
			_, _ = w.Write([]byte(`{"id":"42","key":"SPC"}`))
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	})
	content, err := c.GetContent(context.Background(), "5")
	if err != nil {
		t.Fatal(err)
	}
	if content.Type != "blogpost" || content.Space.Key != "SPC" || content.Version.Number != 3 {
		t.Errorf("unexpected content: %+v", content)
	}
}

func TestResourceContentV2TrashedRemovesFromState(t *testing.T) {
	t.Parallel()
	c := testClientV2(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"5","status":"trashed","title":"Old","spaceId":"42"}`))
	})
	d := schema.TestResourceDataRaw(t, resourceContent().Schema, map[string]interface{}{})
	d.SetId("5")
	if diags := resourceContentRead(context.Background(), d, c); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}
	if d.Id() != "" {
		t.Errorf("expected trashed content to be removed from state, got ID %q", d.Id())
	}
}

func TestClientErrorV2Format(t *testing.T) {
	t.Parallel()
	c := testClientV2(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"errors":[{"status":400,"code":"INVALID_REQUEST_PARAMETER","title":"A page with this title already exists","detail":null}]}`))
	})
	_, err := c.CreateContent(context.Background(), &Content{Type: "page", Title: "t", Space: &Space{Key: "SPC"}})
	if err == nil || !strings.Contains(err.Error(), "A page with this title already exists (INVALID_REQUEST_PARAMETER)") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestGetAttachmentV2(t *testing.T) {
	t.Parallel()
	c := testClientV2(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/attachments/att9":
			_, _ = w.Write([]byte(`{"id":"att9","title":"a.txt","mediaType":"text/plain","version":{"number":2},"downloadLink":"/download/attachments/1/a.txt"}`))
		case "/download/attachments/1/a.txt":
			_, _ = w.Write([]byte("hello"))
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	})
	ctx := context.Background()
	a, err := c.GetAttachment(ctx, "att9")
	if err != nil {
		t.Fatal(err)
	}
	if a.Title != "a.txt" || a.Metadata.MediaType != "text/plain" || a.Version.Number != 2 {
		t.Errorf("unexpected attachment: %+v", a)
	}
	body, err := c.GetAttachmentBody(ctx, a)
	if err != nil || body != "hello" {
		t.Errorf("body = %q, err = %v", body, err)
	}
}

func TestDeleteAttachmentV2(t *testing.T) {
	t.Parallel()
	called := false
	c := testClientV2(t, func(w http.ResponseWriter, r *http.Request) {
		if got := fmt.Sprintf("%s %s", r.Method, r.URL.Path); got != "DELETE /api/v2/attachments/att9" {
			t.Errorf("unexpected request %s", got)
		}
		called = true
		w.WriteHeader(http.StatusNoContent)
	})
	if err := c.DeleteAttachment(context.Background(), "att9"); err != nil || !called {
		t.Errorf("err = %v, called = %t", err, called)
	}
}

func TestResourceAttachmentV2TrashedRemovesFromState(t *testing.T) {
	t.Parallel()
	c := testClientV2(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"att9","status":"trashed","title":"a.txt","version":{"number":1},"downloadLink":"/download/attachments/1/a.txt"}`))
	})
	d := schema.TestResourceDataRaw(t, resourceAttachment().Schema, map[string]interface{}{})
	d.SetId("att9")
	if diags := resourceAttachmentRead(context.Background(), d, c); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}
	if d.Id() != "" {
		t.Errorf("expected a trashed attachment to be removed from state, got ID %q", d.Id())
	}
}
