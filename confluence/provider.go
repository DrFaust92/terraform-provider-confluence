package confluence

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// Provider returns the ResourceProvider for Confluence
func Provider() *schema.Provider {
	return &schema.Provider{
		Schema: map[string]*schema.Schema{
			"site": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "Confluence hostname (<name>.atlassian.net if using Cloud Confluence, otherwise hostname)",
				DefaultFunc: schema.EnvDefaultFunc("CONFLUENCE_SITE", nil),
			},
			"site_scheme": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "Optional https or http scheme to use for API calls",
				DefaultFunc: schema.EnvDefaultFunc("CONFLUENCE_SITE_SCHEME", "https"),
			},
			"public_site": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "Optional public Confluence Server hostname if different than API hostname",
				DefaultFunc: schema.EnvDefaultFunc("CONFLUENCE_PUBLIC_SITE", ""),
			},
			"public_site_scheme": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "Optional https or http scheme to use for public site URLs",
				DefaultFunc: schema.EnvDefaultFunc("CONFLUENCE_PUBLIC_SITE_SCHEME", "https"),
			},
			"context": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "Confluence path context (Will default to /wiki if using an atlassian.net hostname)",
				DefaultFunc: schema.EnvDefaultFunc("CONFLUENCE_CONTEXT", ""),
			},
			"user": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "User's email address for Cloud Confluence or username for Confluence Server",
				DefaultFunc: schema.EnvDefaultFunc("CONFLUENCE_USER", nil),
			},
			"token": {
				Type:        schema.TypeString,
				Required:    true,
				Sensitive:   true,
				Description: "Confluence API Token for Cloud Confluence or password for Confluence Server",
				DefaultFunc: schema.EnvDefaultFunc("CONFLUENCE_TOKEN", nil),
			},
			"api_version": {
				Type:         schema.TypeString,
				Optional:     true,
				Description:  "REST API version for content: v1 or v2. Defaults to v2 for <name>.atlassian.net sites (Confluence Cloud) and v1 otherwise (Server and Data Center). Set v2 for a Cloud site on a custom domain.",
				DefaultFunc:  schema.EnvDefaultFunc("CONFLUENCE_API_VERSION", ""),
				ValidateFunc: validation.StringInSlice([]string{"", "v1", "v2"}, false),
			},
		},
		DataSourcesMap: map[string]*schema.Resource{},
		ResourcesMap: map[string]*schema.Resource{
			"confluence_content":    resourceContent(),
			"confluence_attachment": resourceAttachment(),
		},
		ConfigureContextFunc: providerConfigure,
	}
}

func providerConfigure(_ context.Context, d *schema.ResourceData) (interface{}, diag.Diagnostics) {
	return NewClient(&NewClientInput{
		site:             d.Get("site").(string),
		siteScheme:       d.Get("site_scheme").(string),
		publicSite:       d.Get("public_site").(string),
		publicSiteScheme: d.Get("public_site_scheme").(string),
		context:          d.Get("context").(string),
		token:            d.Get("token").(string),
		user:             d.Get("user").(string),
		apiVersion:       d.Get("api_version").(string),
	}), nil
}
