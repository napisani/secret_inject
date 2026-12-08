package main

import (
	"context"
	"io"

	"github.com/napisani/secret_inject/internal/config"
	"github.com/napisani/secret_inject/internal/source"
	"github.com/napisani/secret_inject/internal/storage"
)

// deps are what the commands reach outside the process: the protected
// store, the providers, the enrollment terminal, an editor, and exec. main
// passes the real ones; tests pass fakes.
type deps struct {
	openStore func(context.Context, *config.StorageConfig, storage.StorePolicy) (*storage.RecordStore, error)
	// fetchRemote fetches a provider's values; nil runs the provider's CLI.
	fetchRemote    source.ProviderFetch
	replaceProcess func(target string, argv, env []string) error
	launchEditor   func(command string, args []string, stdout, stderr io.Writer) error
	enrollment     enrollmentInput
}

func productionDeps() deps {
	return deps{
		openStore:      storage.OpenNative,
		replaceProcess: platformExec,
		launchEditor:   defaultEditorLauncher,
		enrollment:     stdinEnrollment{},
	}
}
