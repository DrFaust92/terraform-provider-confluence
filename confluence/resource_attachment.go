package confluence

import (
	"context"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceAttachment() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceAttachmentCreate,
		ReadContext:   resourceAttachmentRead,
		UpdateContext: resourceAttachmentUpdate,
		DeleteContext: resourceAttachmentDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},

		Schema: map[string]*schema.Schema{
			"data": {
				Type:     schema.TypeString,
				Required: true,
			},
			"title": {
				Type:     schema.TypeString,
				Required: true,
			},
			"media_type": {
				Type:     schema.TypeString,
				Optional: true,
				Default:  "text/plain",
			},
			"version": {
				Type:     schema.TypeInt,
				Computed: true,
			},
			"page": {
				Type:     schema.TypeString,
				Required: true,
			},
		},
	}
}

func resourceAttachmentCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*Client)
	attachmentRequest := attachmentFromResourceData(d)
	pageId := d.Get("page").(string)
	data := d.Get("data").(string)
	attachmentResponse, err := client.CreateAttachment(ctx, attachmentRequest, data, pageId)
	if err != nil {
		return diag.Errorf("creating attachment %q on page %s: %s", attachmentRequest.Title, pageId, err)
	}
	d.SetId(attachmentResponse.Id)
	tflog.Info(ctx, "Created Confluence attachment", map[string]any{"id": d.Id(), "page": pageId})
	return resourceAttachmentRead(ctx, d, m)
}

func resourceAttachmentRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*Client)
	attachmentResponse, err := client.GetAttachment(ctx, d.Id())
	if err != nil {
		if isNotFound(err) && !d.IsNewResource() {
			tflog.Warn(ctx, "Confluence attachment not found, removing from state", map[string]any{"id": d.Id()})
			d.SetId("")
			return nil
		}
		return diag.Errorf("reading attachment %s: %s", d.Id(), err)
	}
	attachmentData, err := client.GetAttachmentBody(ctx, attachmentResponse)
	if err != nil {
		return diag.Errorf("downloading attachment %s: %s", d.Id(), err)
	}
	err = d.Set("data", attachmentData)
	if err != nil {
		return diag.Errorf("setting state for attachment %s: %s", d.Id(), err)
	}
	if err := updateResourceDataFromAttachment(d, attachmentResponse, client); err != nil {
		return diag.Errorf("setting state for attachment %s: %s", d.Id(), err)
	}
	return nil
}

func resourceAttachmentUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*Client)
	attachmentRequest := attachmentFromResourceData(d)
	pageId := d.Get("page").(string)
	data := d.Get("data").(string)
	_, err := client.UpdateAttachment(ctx, attachmentRequest, data, pageId)
	if err != nil {
		return diag.Errorf("updating attachment %s on page %s: %s", d.Id(), pageId, err)
	}
	return resourceAttachmentRead(ctx, d, m)
}

func resourceAttachmentDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*Client)
	pageId := d.Get("page").(string)
	err := client.DeleteAttachment(ctx, d.Id(), pageId)
	if err != nil {
		return diag.Errorf("deleting attachment %s: %s", d.Id(), err)
	}
	// d.SetId("") is automatically called assuming delete returns no errors
	return nil
}

func attachmentFromResourceData(d *schema.ResourceData) *Attachment {
	result := &Attachment{
		Id:   d.Id(),
		Type: "attachment",
		Metadata: &Metadata{
			MediaType: d.Get("media_type").(string),
		},
		Title: d.Get("title").(string),
	}
	version := d.Get("version").(int) // Get returns 0 if unset
	if version > 0 {
		result.Version = &Version{Number: version}
	}
	return result
}

func updateResourceDataFromAttachment(d *schema.ResourceData, attachment *Attachment, client *Client) error {
	d.SetId(attachment.Id)
	m := map[string]interface{}{
		"title":      attachment.Title,
		"version":    attachment.Version.Number,
		"media_type": attachment.Metadata.MediaType,
	}
	for k, v := range m {
		err := d.Set(k, v)
		if err != nil {
			return err
		}
	}
	return nil
}
