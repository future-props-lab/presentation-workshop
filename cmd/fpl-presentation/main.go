package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/future-props-lab/fpl-core/packages/go/apphost"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/assetapi"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/mediarender"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/operations"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/retention"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/sourceassets"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/workshop"
	"github.com/future-props-lab/fpl-core/packages/go/embedded"
	"github.com/future-props-lab/presentation-workshop/internal/exchange"
	"github.com/future-props-lab/presentation-workshop/internal/httpapi"
	"github.com/future-props-lab/presentation-workshop/internal/schema"
	"github.com/future-props-lab/presentation-workshop/internal/storage"
	"github.com/future-props-lab/presentation-workshop/internal/usecase/transfer"
)

func definition() apphost.Definition {
	return apphost.Definition{DisplayName: "演示工坊", HomePath: "/apps/presentation-workshop", Embedded: embedded.Provider{}, ApplicationID: "dsh-presentation-workshop", Version: "0.6.0-dev", Port: 9364, Editors: true, Upgrade: schema.Upgrade, Initialize: func(ctx context.Context, root string) error {
		if err := schema.Initialize(ctx, root); err != nil {
			return err
		}
		return os.Mkdir(filepath.Join(root, "staging"), 0700)
	}, Open: openWorkshop}
}

func openWorkshop(ctx context.Context, runtime apphost.Runtime) (http.Handler, func() error, error) {
	return workshop.Open(ctx, runtime, "presentation", schema.Open, func(w *workshop.Services) (http.Handler, error) {
		db, filesDB, renderDB := w.Business, w.Assets, w.Rendering
		runtime.Editors.OnLastEditorClosed(func(ctx context.Context, owner string) error { return operations.ClearSessionOwner(ctx, db, owner) })
		bindings := sourceassets.SourceOriginalBindings{DB: filesDB, Application: "dsh-presentation-workshop", Service: "presentation"}
		files, err := workshop.OpenLibrary(ctx, runtime, bindings)
		if err != nil {
			return nil, err
		}
		refs, err := retention.New(db, files, "presentation_reference_mutations", "presentation")
		if err != nil {
			return nil, err
		}
		if err := refs.RecoverBeforeServing(ctx); err != nil {
			return nil, err
		}
		store := storage.New(db, files, refs)
		if err := store.RecoverImportsExclusive(ctx); err != nil {
			return nil, err
		}
		w.AddWorkers(refs.Run, files.RunCleanup, store.RunImportOutcomes)
		runtime.Editors.Configure(httpapi.EditorFlush, (storage.StopChecks{Business: db, Files: filesDB, Rendering: renderDB, References: refs}).Blockers)
		mux := http.NewServeMux()
		codec := exchange.NewCodec(os.Getenv("FPL_PRESENTATION_ENGINE_PYTHON"), os.Getenv("FPL_PRESENTATION_ENGINE_SCRIPT"), filepath.Join(runtime.Root, "staging"))
		(httpapi.Projects{Store: store, Transfer: transfer.New(store, codec)}).Install(mux)
		(httpapi.FileBrowser{Store: store}).Install(mux)
		(assetapi.Library{Store: files}).Install(mux)
		(assetapi.Content{Store: files, Renderer: mediarender.FromEnvironment(os.Getenv)}).Install(mux)
		if err := httpapi.InstallAssistantOperations(mux, runtime.Peers); err != nil {
			return nil, err
		}
		return mux, nil
	})
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := apphost.Run(ctx, os.Args[1:], definition()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
