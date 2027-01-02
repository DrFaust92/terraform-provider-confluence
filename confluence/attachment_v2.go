package confluence

import (
	"context"
	"net/url"
)

// v2 has no endpoint to upload attachments, so CreateAttachment and
// UpdateAttachment keep using v1, which Cloud still serves for uploads.

type v2Attachment struct {
	ID           string     `json:"id"`
	Status       string     `json:"status"`
	Title        string     `json:"title"`
	MediaType    string     `json:"mediaType"`
	Version      *v2Version `json:"version"`
	DownloadLink string     `json:"downloadLink"`
	Links        struct {
		Download string `json:"download"`
	} `json:"_links"`
}

func (c *Client) getAttachmentV2(ctx context.Context, id string) (*Attachment, error) {
	var response v2Attachment
	path := v2Path + "/attachments/" + url.PathEscape(id)
	if err := c.Get(ctx, path, &response); err != nil {
		return nil, err
	}
	if err := c.checkStatusV2(path, response.Status); err != nil {
		return nil, err
	}
	attachment := &Attachment{
		Id:       response.ID,
		Title:    response.Title,
		Type:     "attachment",
		Metadata: &Metadata{MediaType: response.MediaType},
		Links:    &AttachmentLinks{Download: response.DownloadLink},
	}
	if attachment.Links.Download == "" {
		attachment.Links.Download = response.Links.Download
	}
	if response.Version != nil {
		attachment.Version = &Version{Number: response.Version.Number}
	}
	return attachment, nil
}

func (c *Client) deleteAttachmentV2(ctx context.Context, id string) error {
	return c.Delete(ctx, v2Path+"/attachments/"+url.PathEscape(id))
}
