package httpapi

import (
	"github.com/future-props-lab/fpl-core/packages/go/apphost"
	"net/http"
)

// InstallAssistantOperations publishes only reads implemented by this provider.
// Public IDs preserve the original automation contract; data stays in this app.
func InstallAssistantOperations(mux *http.ServeMux, peers ...*apphost.PeerRoutes) error {
	return apphost.InstallAssistantCapabilities(mux, []apphost.ReadOperation{
		{ID: "presentation.list_projects", Resource: "presentation", Path: "/v1/presentation-workshop/projects", Summary: "列出本账号文稿", Query: []string{"query", "offset", "limit"}},
		{ID: "presentation.get_project", Project: true, Resource: "presentation", Path: "/v1/presentation-workshop/projects/{project_id}", Summary: "读取本账号文稿"},
		{ID: "presentation.list_templates", Resource: "presentation", Path: "/v1/presentation-workshop/templates", Summary: "列出本账号模板", Query: []string{"query", "offset", "limit"}},
		{ID: "presentation.get_template", Resource: "presentation", Path: "/v1/presentation-workshop/templates/{template_id}", Summary: "读取本账号模板"},
		{ID: "presentation.list_examples", Resource: "presentation", Path: "/v1/presentation-workshop/examples", Summary: "列出本账号示例", Query: []string{"query", "offset", "limit"}},
		{ID: "presentation.get_example", Resource: "presentation", Path: "/v1/presentation-workshop/examples/{example_id}", Summary: "读取本账号示例"},
	}, presentationAssistantWrites(), peers...)
}

func presentationAssistantWrites() []apphost.WriteOperation {
	create := map[string]any{"type": "object", "properties": map[string]any{"title": map[string]any{"type": "string"}, "document": map[string]any{"type": "object"}}, "required": []string{"title"}, "additionalProperties": false}
	update := map[string]any{"type": "object", "properties": map[string]any{"title": map[string]any{"type": "string"}, "document": map[string]any{"type": "object"}, "expected_revision": map[string]any{"type": "integer", "minimum": 0}}, "required": []string{"title", "document", "expected_revision"}, "additionalProperties": false}
	return []apphost.WriteOperation{
		{ID: "presentation.create_project", Resource: "presentation", Method: "POST", Path: "/v1/presentation-workshop/projects", Summary: "创建本账号文稿（需批准）", BodySchema: create},
		{ID: "presentation.put_project", Resource: "presentation", Method: "PUT", Path: "/v1/presentation-workshop/projects/{project_id}", Summary: "按修订保存本账号文稿（需批准）", BodySchema: update},
	}
}
