// Package transfer owns presentation import/export orchestration. Adapters
// supply persistence and format conversion; this package opens no DB or process.
package transfer

import (
	"context"

	"github.com/future-props-lab/presentation-workshop/internal/document"
	"github.com/future-props-lab/presentation-workshop/internal/exchange"
	"github.com/future-props-lab/presentation-workshop/internal/model"
)

type Repository interface {
	Snapshot(context.Context, string, string, int64) (model.Project, document.Document, error)
	CollectExportAssets(context.Context, string, document.Document, []string) (map[string]exchange.File, error)
	ValidateImportPreview(context.Context, string, exchange.Parsed) error
	// The implementation owns atomic business/CAS/reference/receipt writes and
	// durable outcome recovery. The use case never splits those transactions.
	ImportAuthorized(context.Context, string, string, exchange.Parsed, bool, func() error) (model.Project, error)
}
type Codec interface {
	Decode(context.Context, string, []byte) (exchange.Parsed, error)
	Encode(context.Context, document.Document, map[string]exchange.File) ([]byte, error)
}
type Authorize func(context.Context) error
type Service struct {
	repository Repository
	codec      Codec
}

func New(repository Repository, codec Codec) *Service {
	return &Service{repository: repository, codec: codec}
}
