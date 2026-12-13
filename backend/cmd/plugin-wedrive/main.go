// Command plugin-wedrive is the read-only enterprise WeDrive storage plugin.
package main

import (
	"github.com/brf-tech/filex/backend/pkg/pluginsdk"
	"github.com/brf-tech/filex/backend/plugins/wedrive"
)

func main() { pluginsdk.Serve(wedrive.Definition()) }
