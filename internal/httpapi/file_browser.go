package httpapi

import (
	"context"
	"github.com/future-props-lab/fpl-core/apphost"
	"github.com/future-props-lab/fpl-core/protocol"
	"net/http"
)

type FileBrowser struct {
	Store interface {
		FileProjects(context.Context, string) ([]protocol.FileProjectSummary, error)
		FileProjectReferences(context.Context, string, string) ([]string, error)
	}
}

func (f FileBrowser) Install(mux *http.ServeMux) {
	(apphost.ProjectFileBrowser{Projects: f.Store.FileProjects, References: f.Store.FileProjectReferences}).Install(mux)
}
