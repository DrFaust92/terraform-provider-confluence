package confluence

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// Confluence Cloud REST API v2. The v1 content endpoints are deprecated on
// Cloud and can answer 410 Gone; Server and Data Center only offer v1.

const v2Path = "/api/v2"

type v2Body struct {
	Representation string `json:"representation"`
	Value          string `json:"value"`
}

type v2Version struct {
	Number  int    `json:"number"`
	Message string `json:"message,omitempty"`
}

type v2ContentRequest struct {
	ID       string     `json:"id,omitempty"`
	Status   string     `json:"status"`
	Title    string     `json:"title"`
	SpaceID  string     `json:"spaceId,omitempty"`
	ParentID string     `json:"parentId,omitempty"`
	Body     *v2Body    `json:"body"`
	Version  *v2Version `json:"version,omitempty"`
}

type v2Content struct {
	ID       string     `json:"id"`
	Status   string     `json:"status"`
	Title    string     `json:"title"`
	SpaceID  string     `json:"spaceId"`
	ParentID string     `json:"parentId"`
	Version  *v2Version `json:"version"`
	Body     struct {
		Storage *v2Body `json:"storage"`
	} `json:"body"`
	Links struct {
		WebUI string `json:"webui"`
	} `json:"_links"`
}

type v2Space struct {
	ID  string `json:"id"`
	Key string `json:"key"`
}

// v2Collection returns the v2 path for a content type.
func v2Collection(contentType string) (string, error) {
	switch contentType {
	case "", "page":
		return "/pages", nil
	case "blogpost":
		return "/blogposts", nil
	default:
		return "", fmt.Errorf("content type %q is not supported by the Confluence Cloud v2 API (use page or blogpost)", contentType)
	}
}

func (c *Client) createContentV2(ctx context.Context, content *Content) (*Content, error) {
	collection, err := v2Collection(content.Type)
	if err != nil {
		return nil, err
	}
	spaceID, err := c.spaceID(ctx, content.Space.Key)
	if err != nil {
		return nil, err
	}
	request := v2ContentRequestFromContent(content)
	request.SpaceID = spaceID
	var response v2Content
	if err := c.Post(ctx, v2Path+collection, request, &response); err != nil {
		return nil, err
	}
	return c.contentFromV2(ctx, content.Type, &response)
}

func (c *Client) getContentV2(ctx context.Context, id string) (*Content, error) {
	var response v2Content
	contentType := "page"
	path := v2Path + "/pages/" + url.PathEscape(id)
	err := c.Get(ctx, path+"?body-format=storage", &response)
	if isNotFound(err) {
		// The ID may belong to a blog post, e.g. when importing one.
		blogPath := v2Path + "/blogposts/" + url.PathEscape(id)
		if blogErr := c.Get(ctx, blogPath+"?body-format=storage", &response); !isNotFound(blogErr) {
			contentType, path, err = "blogpost", blogPath, blogErr
		}
	}
	if err != nil {
		return nil, err
	}
	if err := c.checkStatusV2(path, response.Status); err != nil {
		return nil, err
	}
	return c.contentFromV2(ctx, contentType, &response)
}

// checkStatusV2 returns a 404 error for content that is in the trash, archived
// or deleted: v2 returns it, while v1 did not by default.
func (c *Client) checkStatusV2(path, status string) error {
	switch status {
	case "", "current", "draft":
		return nil
	}
	return &APIError{
		StatusCode: http.StatusNotFound,
		Status:     "404 Not Found",
		Method:     "GET",
		Path:       c.basePath + path,
		Message:    fmt.Sprintf("content has status %q", status),
	}
}

func (c *Client) updateContentV2(ctx context.Context, content *Content) (*Content, error) {
	collection, err := v2Collection(content.Type)
	if err != nil {
		return nil, err
	}
	request := v2ContentRequestFromContent(content)
	request.ID = content.Id
	request.Version = &v2Version{Number: content.Version.Number}
	var response v2Content
	path := v2Path + collection + "/" + url.PathEscape(content.Id)
	if err := c.Put(ctx, path, request, &response); err != nil {
		return nil, err
	}
	return c.contentFromV2(ctx, content.Type, &response)
}

func (c *Client) deleteContentV2(ctx context.Context, id, contentType string) error {
	collection, err := v2Collection(contentType)
	if err != nil {
		return err
	}
	return c.Delete(ctx, v2Path+collection+"/"+url.PathEscape(id))
}

func v2ContentRequestFromContent(content *Content) *v2ContentRequest {
	request := &v2ContentRequest{
		Status:   "current",
		Title:    content.Title,
		ParentID: content.Parent,
		Body:     &v2Body{Representation: "storage"},
	}
	if content.Body != nil && content.Body.Storage != nil {
		request.Body.Value = content.Body.Storage.Value
	}
	return request
}

// contentFromV2 converts a v2 response to the provider's Content model.
func (c *Client) contentFromV2(ctx context.Context, contentType string, v *v2Content) (*Content, error) {
	if contentType == "" {
		contentType = "page"
	}
	content := &Content{
		Id:     v.ID,
		Type:   contentType,
		Title:  v.Title,
		Parent: v.ParentID,
		Body:   &Body{Storage: &Storage{Representation: "storage"}},
		Links:  &ContentLinks{Context: c.basePath, WebUI: v.Links.WebUI},
	}
	if v.Body.Storage != nil {
		content.Body.Storage.Value = v.Body.Storage.Value
	}
	if v.Version != nil {
		content.Version = &Version{Number: v.Version.Number}
	}
	if v.SpaceID != "" {
		key, err := c.spaceKey(ctx, v.SpaceID)
		if err != nil {
			return nil, err
		}
		content.Space = &Space{Key: key}
	}
	return content, nil
}

// spaceID resolves a space key to the numeric ID that v2 expects.
func (c *Client) spaceID(ctx context.Context, key string) (string, error) {
	c.spaceMu.Lock()
	id, ok := c.spaceIDs[key]
	c.spaceMu.Unlock()
	if ok {
		return id, nil
	}
	var response struct {
		Results []v2Space `json:"results"`
	}
	if err := c.Get(ctx, v2Path+"/spaces?keys="+url.QueryEscape(key), &response); err != nil {
		return "", fmt.Errorf("looking up space %q: %w", key, err)
	}
	for _, s := range response.Results {
		if strings.EqualFold(s.Key, key) {
			c.cacheSpace(s)
			return s.ID, nil
		}
	}
	return "", fmt.Errorf("space %q not found", key)
}

// spaceKey resolves a v2 space ID to its key, which is what the provider
// stores in state.
func (c *Client) spaceKey(ctx context.Context, id string) (string, error) {
	c.spaceMu.Lock()
	key, ok := c.spaceKeys[id]
	c.spaceMu.Unlock()
	if ok {
		return key, nil
	}
	var response v2Space
	if err := c.Get(ctx, v2Path+"/spaces/"+url.PathEscape(id), &response); err != nil {
		return "", fmt.Errorf("looking up space %s: %w", id, err)
	}
	if response.ID == "" {
		response.ID = id
	}
	c.cacheSpace(response)
	return response.Key, nil
}

func (c *Client) cacheSpace(s v2Space) {
	c.spaceMu.Lock()
	defer c.spaceMu.Unlock()
	c.spaceIDs[s.Key] = s.ID
	c.spaceKeys[s.ID] = s.Key
}
