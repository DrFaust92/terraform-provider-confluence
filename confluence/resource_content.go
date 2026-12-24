package confluence

import (
	"context"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourceContent() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceContentCreate,
		ReadContext:   resourceContentRead,
		UpdateContext: resourceContentUpdate,
		DeleteContext: resourceContentDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},

		Schema: map[string]*schema.Schema{
			"type": {
				Type:     schema.TypeString,
				Optional: true,
				Default:  "page",
			},
			"space": {
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				DefaultFunc: schema.EnvDefaultFunc("CONFLUENCE_SPACE", nil),
			},
			"body": {
				Type:             schema.TypeString,
				Required:         true,
				DiffSuppressFunc: resourceContentDiffBody,
			},
			"title": {
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validation.StringLenBetween(0, 255),
			},
			"version": {
				Type:     schema.TypeInt,
				Computed: true,
			},
			"url": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"parent": {
				Type:             schema.TypeString,
				Optional:         true,
				Default:          "",
				DiffSuppressFunc: resourceContentDiffParent,
			},
		},
	}
}

func resourceContentCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*Client)
	contentRequest := contentFromResourceData(d)
	contentResponse, err := client.CreateContent(ctx, contentRequest)
	if err != nil {
		return diag.Errorf("creating content %q in space %s: %s", contentRequest.Title, contentRequest.Space.Key, err)
	}
	d.SetId(contentResponse.Id)
	tflog.Info(ctx, "Created Confluence content", map[string]any{"id": d.Id()})
	return resourceContentRead(ctx, d, m)
}

func resourceContentRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*Client)
	contentResponse, err := client.GetContent(ctx, d.Id())
	if err != nil {
		if isNotFound(err) && !d.IsNewResource() {
			tflog.Warn(ctx, "Confluence content not found, removing from state", map[string]any{"id": d.Id()})
			d.SetId("")
			return nil
		}
		return diag.Errorf("reading content %s: %s", d.Id(), err)
	}
	if err := updateResourceDataFromContent(d, contentResponse, client); err != nil {
		return diag.Errorf("setting state for content %s: %s", d.Id(), err)
	}
	return nil
}

func resourceContentUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*Client)
	contentRequest := contentFromResourceData(d)
	_, err := client.UpdateContent(ctx, contentRequest)
	if err != nil {
		// Keep the prior state values: the change was not applied.
		d.Partial(true)
		return diag.Errorf("updating content %s: %s", d.Id(), err)
	}
	return resourceContentRead(ctx, d, m)
}

func resourceContentDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	client := m.(*Client)
	err := client.DeleteContent(ctx, d.Id())
	if err != nil {
		return diag.Errorf("deleting content %s: %s", d.Id(), err)
	}
	// d.SetId("") is automatically called assuming delete returns no errors
	return nil
}

func contentFromResourceData(d *schema.ResourceData) *Content {
	result := &Content{
		Id:   d.Id(),
		Type: d.Get("type").(string),
		Space: &Space{
			Key: d.Get("space").(string),
		},
		Body: &Body{
			Storage: &Storage{
				Value:          d.Get("body").(string),
				Representation: "storage",
			},
		},
		Title: d.Get("title").(string),
	}
	result.Version = versionFromResourceData(d)
	parent := d.Get("parent").(string)
	if parent != "" {
		result.Ancestors = []*Content{
			{
				Id:   parent,
				Type: "page",
			},
		}
	}
	return result
}

func updateResourceDataFromContent(d *schema.ResourceData, content *Content, client *Client) error {
	d.SetId(content.Id)
	m := map[string]interface{}{
		"type":    content.Type,
		"space":   content.Space.Key,
		"body":    content.Body.Storage.Value,
		"title":   content.Title,
		"version": content.Version.Number,
		"url":     client.URL(content.Links.Context + content.Links.WebUI),
	}
	if len(content.Ancestors) > 1 {
		m["parent"] = content.Ancestors[len(content.Ancestors)-1].Id
	}
	return setResourceData(d, m)
}

// macroIDRegexp matches macro-id attributes, which change on every page update.
var macroIDRegexp = regexp.MustCompile(` *ac:macro-id="[\w\d\-]*" *`)

// Body was showing as requiring changes when there weren't any. It appears there
// are some whitespace differences between the old and new. This supresses the
// false differences by comparing the trimmed strings
func resourceContentDiffBody(k, old, new string, d *schema.ResourceData) bool {
	old = strings.TrimSpace(old)
	new = strings.TrimSpace(new)

	// Ignore macro-id which changes on page update
	old = macroIDRegexp.ReplaceAllString(old, "${1}")
	new = macroIDRegexp.ReplaceAllString(new, "${1}")
	return old == new

}

// If the parent was not set, running diff will show the actual value for old and
// the empty value for new. This case is supressed.
func resourceContentDiffParent(k, old, new string, d *schema.ResourceData) bool {
	return (new == "") || (old == new)
}
