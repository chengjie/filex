// Package filexnas_migrations keeps fork migrations outside the upstream version sequence.
package filexnas_migrations

import "embed"

// FS contains unchanged historical filexnas migrations, tracked separately.
//go:embed sqlite/*.sql postgres/*.sql mysql/*.sql
var FS embed.FS
