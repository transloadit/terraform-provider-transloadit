---
layout: "transloadit"
page_title: "Transloadit: template credential"
description: |-
Manages Transloadit Template Credential
---

# Resource: transloadit_template_credential

Manages Transloadit Templates Credential
For additional details please refer to the [Transloadit documentation](https://transloadit.com/docs/topics/template-credentials/).

## Example Usage

```hcl
provider "transloadit" {

}

resource "transloadit_template_credential" "s3" {
  name = "S3_CREDENTIALS"
  type = "s3"
  content = <<EOT
  {
	"bucket" : "mybucket",
	"bucket_region" : "us-east-1",
    "key" : "mykey",
	"secret" : "mysecret"
   }
EOT
}

resource "transloadit_template" "my-terraform-template" {
	name     = "my-terraform-template"
	template = <<EOT
{
  "steps": {
    ":original": {
      "robot": "/upload/handle"
    },
    [... different steps ...]
    "exported": {
      "use": [ ":original", "encoded", "thumbed"], 
      "credentials": "${transloadit_template_credential.s3.name}",
      "robot": "/s3/store"
    }
  }
}
EOT
}
```

## Argument Reference

The following arguments are supported:

- `name` - (Required) Name of the Template credential to be added
- `type` - (Required) Type of Template credential to be added
- `content` - (Required) JSON of the template credential. Go to the [documentation](https://transloadit.com/docs/transcoding/) for information about the parameters needed.
  Examples: 
  - s3 credentials: https://transloadit.com/docs/transcoding/file-importing/s3-import/#credentials
  - backblaze: https://transloadit.com/docs/transcoding/file-importing/backblaze-import/#credentials
  - sftp: https://transloadit.com/docs/transcoding/file-importing/sftp-import/#credentials

## Attributes Reference

- `id` - The Template credential ID reference from Transloadit, e.g. `908ab54f2c4b479184db637709320c85`
- `name` - The Template credential slug reference from Transloadit, e.g. `S3_CREDENTIALS`
- `type` -  The Template credential type
- `content` - The Template credential content
- `created` - Creation date of the Template credential
- `modified` - Last modified date of the Template credential

## Update 

`name` and `content` argument can be updated without recreating template credential. 
Change of `type` will trigger a delete/creation of the resource

## Secrets

- Terraform stores `content`, including its secrets, as plain text in the state. Protect your state accordingly.
- The API masks secrets, so Terraform cannot detect when a secret was changed outside of Terraform.
  Changing `content` sends all of it, so first update your configuration if you rotated a secret elsewhere.
- Removing a field from `content` does not clear it at Transloadit, so a removed secret keeps showing a change. See
  [updating credentials](https://transloadit.com/docs/api/template-credentials-credentials-id-put/) for which fields can
  be cleared and how.

## Import

Template credential can be imported using the `id`, e.g.

```bash
$ terraform import transloadit_template_credential.my_template 908ab54f2c4b479184db637709320c85
```

The API masks secrets, so the first plan after an import shows a change to `content`, even if your configuration
matches. If it lists every stored secret, applying it settles the plan.
