package confluence

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// maxErrorBodyLen caps how much of an undecodable error response is included
// in an error message.
const maxErrorBodyLen = 1024

// Client provides a connection to the Confluence API
type Client struct {
	client    *http.Client
	baseURL   *url.URL
	basePath  string
	publicURL *url.URL
	user      string
	token     string
	// v2 selects the Confluence Cloud REST API v2 for content.
	v2 bool

	spaceMu   sync.Mutex
	spaceIDs  map[string]string // space key -> ID
	spaceKeys map[string]string // space ID -> key
}

// NewClientInput provides information to connect to the Confluence API
type NewClientInput struct {
	site             string
	siteScheme       string
	publicSite       string
	publicSiteScheme string
	context          string
	user             string
	token            string
	// apiVersion is "v1", "v2", or "" to pick v2 for atlassian.net sites.
	apiVersion string
}

// ErrorResponse describes why a request failed
type ErrorResponse struct {
	StatusCode int `json:"statusCode,omitempty"`
	Data       struct {
		Authorized bool     `json:"authorized,omitempty"`
		Valid      bool     `json:"valid,omitempty"`
		Errors     []string `json:"errors,omitempty"`
		Successful bool     `json:"successful,omitempty"`
	} `json:"data,omitempty"`
	Message string `json:"message,omitempty"`
	// Errors is the v2 error format.
	Errors []struct {
		Status int    `json:"status,omitempty"`
		Code   string `json:"code,omitempty"`
		Title  string `json:"title,omitempty"`
		Detail string `json:"detail,omitempty"`
	} `json:"errors,omitempty"`
}

// APIError is returned when the Confluence API responds with an unexpected
// HTTP status code.
type APIError struct {
	StatusCode int
	Status     string
	Method     string
	Path       string
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s\n\n%s %s\n\n%s", e.Status, e.Method, e.Path, e.Message)
}

// isNotFound reports whether err is an API error with HTTP status 404.
func isNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

// NewClient returns an authenticated client ready to use
func NewClient(input *NewClientInput) *Client {
	publicURL := url.URL{
		Scheme: input.publicSiteScheme,
		Host:   input.site,
	}
	if input.publicSite != "" {
		publicURL.Host = input.publicSite
	}

	basePath := input.context

	// Default to /wiki if using Confluence Cloud`
	cloud := strings.HasSuffix(input.site, ".atlassian.net")
	if cloud {
		basePath = "/wiki"
	}
	v2 := cloud
	switch input.apiVersion {
	case "v1":
		v2 = false
	case "v2":
		v2 = true
	}
	baseURL := url.URL{
		Scheme: input.siteScheme,
		Host:   input.site,
	}
	return &Client{
		client: &http.Client{
			Timeout: time.Second * 10,
		},
		baseURL:   &baseURL,
		basePath:  basePath,
		publicURL: &publicURL,
		user:      input.user,
		token:     input.token,
		v2:        v2,
		spaceIDs:  map[string]string{},
		spaceKeys: map[string]string{},
	}
}

// GetString uses the client to send a GET request and returns a string
func (c *Client) GetString(ctx context.Context, path string) (string, error) {
	responseBody, err := c.doRaw(ctx, "GET", path, "", new(bytes.Buffer))
	if err != nil {
		return "", err
	}
	return responseBody.String(), nil
}

// Get uses the client to send a GET request
func (c *Client) Get(ctx context.Context, path string, result interface{}) error {
	return c.do(ctx, "GET", path, "", new(bytes.Buffer), result)
}

// Delete uses the client to send a DELETE request
func (c *Client) Delete(ctx context.Context, path string) error {
	return c.do(ctx, "DELETE", path, "", new(bytes.Buffer), nil)
}

// Post uses the client to send a POST request
func (c *Client) Post(ctx context.Context, path string, body interface{}, result interface{}) error {
	return c.doJSON(ctx, "POST", path, body, result)
}

// Put uses the client to send a PUT request
func (c *Client) Put(ctx context.Context, path string, body interface{}, result interface{}) error {
	return c.doJSON(ctx, "PUT", path, body, result)
}

// PostForm uses the client to send a multi-part form POST request
func (c *Client) PostForm(ctx context.Context, path, filename, body string, result interface{}) error {
	return c.doForm(ctx, "POST", path, filename, body, result)
}

// PutForm uses the client to send a multi-part form PUT request
func (c *Client) PutForm(ctx context.Context, path, filename, body string, result interface{}) error {
	return c.doForm(ctx, "PUT", path, filename, body, result)
}

// doJSON sends body encoded as JSON.
func (c *Client) doJSON(ctx context.Context, method, path string, body interface{}, result interface{}) error {
	b, err := jsonBytesBuffer(body)
	if err != nil {
		return err
	}
	return c.do(ctx, method, path, "application/json", b, result)
}

// doForm sends body as the file part of a multi-part form.
func (c *Client) doForm(ctx context.Context, method, path, filename, body string, result interface{}) error {
	b, ct, err := formBytesBuffer(filename, body)
	if err != nil {
		return err
	}
	return c.do(ctx, method, path, ct, b, result)
}

func jsonBytesBuffer(body interface{}) (*bytes.Buffer, error) {
	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return bytes.NewBuffer(bodyBytes), nil
}

func bytesBufferJSON(bodyBytes *bytes.Buffer, result interface{}) error {
	if result == nil {
		return nil
	}
	reader := bytes.NewReader(bodyBytes.Bytes())
	return json.NewDecoder(reader).Decode(&result)
}

// formBytesBuffer returns the body as a multi-part form and the content type
func formBytesBuffer(filename, body string) (*bytes.Buffer, string, error) {
	bodyBytes := &bytes.Buffer{}
	writer := multipart.NewWriter(bodyBytes)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return nil, "", err
	}
	_, err = io.WriteString(part, body)
	if err != nil {
		return nil, "", err
	}
	err = writer.Close()
	if err != nil {
		return nil, "", err
	}
	return bodyBytes, writer.FormDataContentType(), nil
}

func (c *Client) do(ctx context.Context, method, path, contentType string, body *bytes.Buffer, result interface{}) error {
	responseBody, err := c.doRaw(ctx, method, path, contentType, body)
	if err != nil {
		return err
	}
	if err := bytesBufferJSON(responseBody, result); err != nil {
		return fmt.Errorf("decoding response to %s %s: %w", method, c.basePath+path, err)
	}
	return nil
}

// doRaw uses the client to send a specified request
func (c *Client) doRaw(ctx context.Context, method, path, contentType string, body *bytes.Buffer) (*bytes.Buffer, error) {
	fullPath := c.basePath + path
	u, err := c.baseURL.Parse(fullPath)
	if err != nil {
		return nil, fmt.Errorf("parsing request path %q: %w", fullPath, err)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, fmt.Errorf("creating %s %s request: %w", method, fullPath, err)
	}
	// Only send credentials to the configured API host.
	if u.Scheme == c.baseURL.Scheme && u.Host == c.baseURL.Host {
		req.SetBasicAuth(c.user, c.token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Add("X-Atlassian-Token", "nocheck")
	tflog.Debug(ctx, "Sending Confluence API request", map[string]any{
		"method": method,
		"path":   fullPath,
	})
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, fullPath, err)
	}
	defer resp.Body.Close()
	tflog.Debug(ctx, "Received Confluence API response", map[string]any{
		"method": method,
		"path":   fullPath,
		"status": resp.StatusCode,
	})
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &APIError{
			StatusCode: resp.StatusCode,
			Status:     resp.Status,
			Method:     method,
			Path:       fullPath,
			Message:    errorMessage(resp.Body),
		}
	}
	result := new(bytes.Buffer)
	_, err = result.ReadFrom(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response to %s %s: %w", method, fullPath, err)
	}
	return result, nil
}

// errorMessage describes an error response body. It decodes the Confluence
// error format when possible and otherwise returns the raw body, truncated.
func errorMessage(r io.Reader) string {
	raw, err := io.ReadAll(io.LimitReader(r, maxErrorBodyLen+1))
	if err != nil {
		return fmt.Sprintf("could not read error response: %s", err)
	}
	var errResponse ErrorResponse
	if err := json.Unmarshal(raw, &errResponse); err == nil && (errResponse.Message != "" || len(errResponse.Errors) > 0) {
		return errResponse.String()
	}
	if len(raw) > maxErrorBodyLen {
		return string(raw[:maxErrorBodyLen]) + "... (truncated)"
	}
	return string(raw)
}

func (e *ErrorResponse) String() string {
	if len(e.Errors) > 0 {
		lines := make([]string, 0, len(e.Errors))
		for _, err := range e.Errors {
			line := err.Title
			if err.Detail != "" {
				line += ": " + err.Detail
			}
			if err.Code != "" {
				line += " (" + err.Code + ")"
			}
			lines = append(lines, line)
		}
		return strings.Join(lines, "\n")
	}
	d := e.Data
	var errorsString string
	if len(d.Errors) > 0 {
		errorsString = fmt.Sprintf("\n  * %s", strings.Join(d.Errors, "\n  * "))
	}
	return fmt.Sprintf("%s\nAuthorized: %t\nValid: %t\nSuccessful: %t%s",
		e.Message, d.Authorized, d.Valid, d.Successful, errorsString)
}

// URL returns the public URL for a given path
func (c *Client) URL(path string) string {
	u, err := c.publicURL.Parse(path)
	if err != nil {
		return ""
	}
	return u.String()
}
