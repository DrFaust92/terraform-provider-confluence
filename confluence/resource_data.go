// Package confluence implements the Terraform provider for Atlassian Confluence.
package confluence

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// versionFromResourceData returns the version stored in state, or nil if it
// is not set yet.
func versionFromResourceData(d *schema.ResourceData) *Version {
	version := d.Get("version").(int) // Get returns 0 if unset
	if version > 0 {
		return &Version{Number: version}
	}
	return nil
}

// setResourceData sets each attribute in values on d.
func setResourceData(d *schema.ResourceData, values map[string]interface{}) error {
	for k, v := range values {
		if err := d.Set(k, v); err != nil {
			return err
		}
	}
	return nil
}
