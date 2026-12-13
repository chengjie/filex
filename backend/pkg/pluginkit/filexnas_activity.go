package pluginkit

import "github.com/brf-tech/filex/backend/pkg/pluginkit/wire"

// ActivityList reads recent uploads and updates visible to the current person.
// Requires the FilexNAS host extension and the explicit activity:read grant.
func ActivityList(query wire.ActivityQuery) (wire.ActivityPage, error) {
	var page wire.ActivityPage
	err := callJSON(hostActivityList, query, &page)
	return page, err
}
