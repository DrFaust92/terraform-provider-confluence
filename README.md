# Terraform Provider for Confluence

[![Terraform Registry](https://img.shields.io/badge/terraform-registry-blueviolet)](https://registry.terraform.io/providers/DrFaust92/confluence/latest)
[![Release](https://img.shields.io/github/v/release/DrFaust92/terraform-provider-confluence)](https://github.com/DrFaust92/terraform-provider-confluence/releases)
[![Tests](https://github.com/DrFaust92/terraform-provider-confluence/actions/workflows/make-test.yml/badge.svg)](https://github.com/DrFaust92/terraform-provider-confluence/actions/workflows/make-test.yml)

Publish [Confluence](https://www.atlassian.com/software/confluence) pages, blog posts and attachments with Terraform. Useful for documentation that describes your infrastructure, such as endpoints, environments and inventories. Works with Confluence Cloud, Server and Data Center.

[Documentation](https://registry.terraform.io/providers/DrFaust92/confluence/latest/docs) | [Releases](https://github.com/DrFaust92/terraform-provider-confluence/releases) | [Issues](https://github.com/DrFaust92/terraform-provider-confluence/issues)

## Usage

```terraform
terraform {
  required_providers {
    confluence = {
      source  = "DrFaust92/confluence"
      version = "~> 0.4"
    }
  }
}

provider "confluence" {
  site  = "my-site.atlassian.net"
  user  = "you@example.com"
  token = var.confluence_token
}

variable "confluence_token" {
  type      = string
  sensitive = true
}

resource "confluence_content" "page" {
  space = "DOCS"
  title = "Environments"
  body  = "<p>This page is managed by Terraform</p>"
}

resource "confluence_attachment" "notes" {
  page  = confluence_content.page.id
  title = "notes.txt"
  data  = "Attached by Terraform"
}
```

## Authentication

| Confluence | `user` | `token` |
|---|---|---|
| Cloud | Your account email | An [Atlassian API token](https://id.atlassian.com/manage-profile/security/api-tokens) |
| Server and Data Center | Your username | Your password |

They can also be set with `CONFLUENCE_SITE`, `CONFLUENCE_USER` and `CONFLUENCE_TOKEN`. See the [provider documentation](docs/index.md) for the other settings.

## Resources and data sources

**Resources:** [`confluence_attachment`](docs/resources/confluence_attachment.md), [`confluence_content`](docs/resources/confluence_content.md)

## Requirements

- [Terraform](https://developer.hashicorp.com/terraform/install) 1.0 or later
- Confluence Cloud, Server or Data Center

## Development

You need [Go](https://go.dev/doc/install), at the version in `go.mod`.

```sh
make build    # build the provider
make test     # unit tests
make install  # install the provider locally
```

See [CONTRIBUTING.md](.github/CONTRIBUTING.md) before you open a pull request, and [examples/](examples/) for longer examples.

## Credits

Originally created by [chesshacker](https://github.com/chesshacker) as [chesshacker/terraform-provider-confluence](https://github.com/chesshacker/terraform-provider-confluence). Thank you to everyone who has contributed.

## License

[MPL-2.0](LICENSE)
