// Command forms is the service of the extension com.ctoup.forms: an answer to
// a public form becomes a card on the board of a team.
package main

import (
	"context"
	_ "embed"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	officeext "github.com/cto-up/office-ext-go"
)

//go:embed extension.json
var manifest []byte

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, log); err != nil {
		log.Error("the service stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, log *slog.Logger) error {
	cfg, err := officeext.ConfigFromEnv(ctx, manifest, migrations...)
	if err != nil {
		return err
	}
	cfg.Logger = log
	if os.Getenv("OFFICE_EXT_TABLES_ONLY") == "1" {
		return officeext.Serve(ctx, cfg, &service{})
	}
	db, err := openStore(cfg.Store)
	if err != nil {
		return err
	}
	address, err := publicAddress(cfg)
	if err != nil {
		return err
	}
	return serve(ctx, cfg, newService(db, log, address, []byte(os.Getenv("ENCRYPTION_KEY"))))
}
