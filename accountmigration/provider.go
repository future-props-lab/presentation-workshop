// Package accountmigration registers the application's stopped storage adapter.
package accountmigration

import (
	"github.com/future-props-lab/fpl-core/packages/go/accountmerge"
	"github.com/future-props-lab/presentation-workshop/internal/schema"
)

func Provider() accountmerge.Provider {
	return accountmerge.Provider{App: "dsh-presentation-workshop", Service: "presentation", Projects: "presentation_projects", Port: 9364, Open: schema.Open, UpgradeBusiness: schema.Upgrade, Restricted: []string{}}
}
