package main

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/plugin"
	"github.com/transloadit/terraform-provider-transloadit/transloadit"
)

// version is set by GoReleaser.
var version = "dev"

func main() {
	transloadit.Version = version
	plugin.Serve(&plugin.ServeOpts{
		ProviderFunc: func() *schema.Provider {
			return transloadit.Provider()
		},
	})
}
