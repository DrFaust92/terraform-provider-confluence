package confluence

import (
	"context"
	"fmt"
)

type AttachmentResults struct {
	Results []Attachment `json:"results,omitempty"`
}

// Attachment is a primary resource in Confluence
type Attachment struct {
	Id       string           `json:"id,omitempty"`
	Metadata *Metadata        `json:"metadata,omitempty"`
	Title    string           `json:"title,omitempty"` // filename
	Type     string           `json:"type,omitempty"`  // always "attachment"
	Version  *Version         `json:"version,omitempty"`
	Links    *AttachmentLinks `json:"_links,omitempty"`
}

// Metadata is part of an Attachment
type Metadata struct {
	MediaType string `json:"mediaType,omitempty"`
}

// AttachmentLinks is part of Content
type AttachmentLinks struct {
	Context  string `json:"context,omitempty"`  // ""
	Download string `json:"download,omitempty"` // prefix with Context
}

func (c *Client) CreateAttachment(ctx context.Context, attachment *Attachment, data, pageId string) (*Attachment, error) {
	var response AttachmentResults
	path := fmt.Sprintf("/rest/api/content/%s/child/attachment", pageId)
	if err := c.PostForm(ctx, path, attachment.Title, data, &response); err != nil {
		return nil, err
	}
	if len(response.Results) != 1 {
		return nil, fmt.Errorf("unexpected number of results (%d) returned when creating attachment %q on page %s", len(response.Results), attachment.Title, pageId)
	}
	return &response.Results[0], nil
}

func (c *Client) UpdateAttachment(ctx context.Context, attachment *Attachment, data, pageId string) (*Attachment, error) {
	var response AttachmentResults
	if attachment.Version == nil {
		return nil, fmt.Errorf("updating attachment %s: current version is unknown", attachment.Id)
	}
	attachment.Version.Number++
	path := fmt.Sprintf("/rest/api/content/%s/child/attachment/%s", pageId, attachment.Id)
	if err := c.PutForm(ctx, path, attachment.Title, data, &response); err != nil {
		return nil, err
	}
	if len(response.Results) != 1 {
		return nil, fmt.Errorf("unexpected number of results (%d) returned when updating attachment %s", len(response.Results), attachment.Id)
	}
	return &response.Results[0], nil
}

func (c *Client) GetAttachment(ctx context.Context, id string) (*Attachment, error) {
	var response Attachment
	path := fmt.Sprintf("/rest/api/content/%s?expand=version", id)
	if err := c.Get(ctx, path, &response); err != nil {
		return nil, err
	}
	return &response, nil
}

func (c *Client) GetAttachmentBody(ctx context.Context, attachment *Attachment) (string, error) {
	if attachment.Links == nil || attachment.Links.Download == "" {
		return "", fmt.Errorf("attachment %s has no download link", attachment.Id)
	}
	result, err := c.GetString(ctx, attachment.Links.Download)
	if err != nil {
		return "", err
	}
	return result, nil
}

func (c *Client) DeleteAttachment(ctx context.Context, id, pageId string) error {
	path := fmt.Sprintf("/rest/api/content/%s", id)
	if err := c.Delete(ctx, path); err != nil {
		return err
	}
	return nil
}
