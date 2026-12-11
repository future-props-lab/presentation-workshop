package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/future-props-lab/fpl-core/packages/go/apphost"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/assetapi"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/assets"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/mediarender"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/operations"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/retention"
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
	}, Open: func(ctx context.Context, runtime apphost.Runtime) (http.Handler, func() error, error) {
		db, err := schema.Open(ctx, runtime.Root, "presentation")
		if err != nil {
			return nil, nil, err
		}
		if err := operations.PrepareSession(ctx, db); err != nil {
			db.Close()
			return nil, nil, err
		}
		runtime.Editors.OnLastEditorClosed(func(ctx context.Context, owner string) error { return operations.ClearSessionOwner(ctx, db, owner) })
		filesDB, err := schema.Open(ctx, runtime.Root, "assets")
		if err != nil {
			db.Close()
			return nil, nil, err
		}
		renderDB, err := schema.Open(ctx, runtime.Root, "rendering")
		if err != nil {
			filesDB.Close()
			db.Close()
			return nil, nil, err
		}
		cleanup := func() error { return errors.Join(renderDB.Close(), filesDB.Close(), db.Close()) }
		files, err := assets.New(ctx, filesDB, filepath.Join(runtime.Root, "assets"))
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		files, err = configureSourceOriginals(ctx, runtime, filesDB, files)
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		refs, err := retention.New(db, files, "presentation_reference_mutations", "presentation")
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		if err := refs.RecoverExclusive(ctx); err != nil {
			cleanup()
			return nil, nil, err
		}
		if err := refs.ResumePending(ctx); err != nil {
			cleanup()
			return nil, nil, err
		}
		store := storage.New(db, files, refs)
		if err := store.RecoverImportsExclusive(ctx); err != nil {
			cleanup()
			return nil, nil, err
		}
		workers, cancel := context.WithCancel(context.Background())
		var group sync.WaitGroup
		group.Go(func() { refs.Run(workers) })
		group.Go(func() { files.RunCleanup(workers) })
		group.Go(func() { store.RunImportOutcomes(workers) })
		closeApplication := func() error { cancel(); group.Wait(); return cleanup() }
		runtime.Editors.Configure(httpapi.EditorFlush, (storage.StopChecks{Business: db, Files: filesDB, Rendering: renderDB, References: refs}).Blockers)
		mux := http.NewServeMux()
		codec := exchange.NewCodec(os.Getenv("FPL_PRESENTATION_ENGINE_PYTHON"), os.Getenv("FPL_PRESENTATION_ENGINE_SCRIPT"), filepath.Join(runtime.Root, "staging"))
		(httpapi.Projects{Store: store, Transfer: transfer.New(store, codec)}).Install(mux)
		(httpapi.FileBrowser{Store: store}).Install(mux)
		(assetapi.Library{Store: files}).Install(mux)
		imageEngine := mediarender.PythonEngine{Python: os.Getenv("FPL_MEDIA_ENGINE_PYTHON"), Script: os.Getenv("FPL_MEDIA_ENGINE_SCRIPT")}
		(assetapi.Content{Store: files, Renderer: mediarender.NewWithVideo(imageEngine, mediarender.VideoEngine{FFmpeg: filepath.Join(os.Getenv("FPL_MEDIA_ENGINE_TOOL_DIRECTORY"), "ffmpeg"), Encoder: imageEngine})}).Install(mux)
		if err := httpapi.InstallAssistantOperations(mux, runtime.Peers); err != nil {
			return nil, nil, errors.Join(err, closeApplication())
		}
		return mux, closeApplication, nil
	}}
}
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := apphost.Run(ctx, os.Args[1:], definition()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
