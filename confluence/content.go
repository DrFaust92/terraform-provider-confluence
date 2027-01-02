package confluence

import (
	"context"
	"fmt"
)

// Body is part of Content
type Body struct {
	Storage *Storage `json:"storage,omitempty"`
}

// Content is a primary resource in Confluence
type Content struct {
	Id        string        `json:"id,omitempty"`
	Type      string        `json:"type,omitempty"`
	Title     string        `json:"title,omitempty"`
	Space     *Space        `json:"space,omitempty"`
	Version   *Version      `json:"version,omitempty"`
	Body      *Body         `json:"body,omitempty"`
	Links     *ContentLinks `json:"_links,omitempty"`
	Ancestors []*Content    `json:"ancestors,omitempty"`
	// Parent is the ID of the parent page, or "" if unknown or not set. It is
	// sent to v1 as Ancestors and to v2 as parentId.
	Parent string `json:"-"`
}

// ContentLinks is part of Content
type ContentLinks struct {
	Context string `json:"context,omitempty"`
	WebUI   string `json:"webui,omitempty"`
}

// Space is part of Content
type Space struct {
	Key string `json:"key,omitempty"`
}

// Storage is part of Body
type Storage struct {
	Value          string `json:"value,omitempty"`
	Representation string `json:"representation,omitempty"`
}

// Version is part of Content
type Version struct {
	Number int `json:"number,omitempty"`
}

// setV1Ancestors fills the Ancestors field that v1 uses to set the parent.
func setV1Ancestors(content *Content) {
	if content.Parent != "" {
		content.Ancestors = []*Content{{Id: content.Parent, Type: "page"}}
	}
}

func (c *Client) CreateContent(ctx context.Context, content *Content) (*Content, error) {
	if c.v2 {
		return c.createContentV2(ctx, content)
	}
	setV1Ancestors(content)
	var response Content
	if err := c.Post(ctx, "/rest/api/content", content, &response); err != nil {
		return nil, err
	}
	return &response, nil
}

func (c *Client) GetContent(ctx context.Context, id string) (*Content, error) {
	if c.v2 {
		return c.getContentV2(ctx, id)
	}
	var response Content
	path := fmt.Sprintf("/rest/api/content/%s?expand=space,body.storage,version,ancestors", id)
	if err := c.Get(ctx, path, &response); err != nil {
		return nil, err
	}
	// The first ancestor is the space homepage: only report a parent below it.
	if len(response.Ancestors) > 1 {
		response.Parent = response.Ancestors[len(response.Ancestors)-1].Id
	}
	return &response, nil
}

func (c *Client) UpdateContent(ctx context.Context, content *Content) (*Content, error) {
	var response Content
	if content.Version == nil {
		return nil, fmt.Errorf("updating content %s: current version is unknown", content.Id)
	}
	content.Version.Number++
	if c.v2 {
		return c.updateContentV2(ctx, content)
	}
	setV1Ancestors(content)
	path := fmt.Sprintf("/rest/api/content/%s", content.Id)
	if err := c.Put(ctx, path, content, &response); err != nil {
		return nil, err
	}
	return &response, nil
}

// DeleteContent deletes a page or blog post; contentType picks the v2 endpoint.
func (c *Client) DeleteContent(ctx context.Context, id, contentType string) error {
	if c.v2 {
		return c.deleteContentV2(ctx, id, contentType)
	}
	return c.Delete(ctx, fmt.Sprintf("/rest/api/content/%s", id))
}
