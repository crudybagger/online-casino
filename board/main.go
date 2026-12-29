package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	migrate := flag.Bool("migrate", false, "apply pending database migrations and exit")
	grant := flag.Bool("grant-runtime", false, "grant the pre-provisioned rollroom runtime roles access during migration")
	flag.Parse()
	if *grant && !*migrate {
		slog.Error("-grant-runtime requires -migrate")
		os.Exit(2)
	}
	if err := run(*migrate, *grant); err != nil {
		slog.Error("board stopped", "error", err)
		os.Exit(1)
	}
}

func newApplication(config Config, dbs databases, logger *slog.Logger) (*HTTPServer, error) {
	metrics := newPrometheusMetrics()
	if len(dbs) == 0 {
		if config.cookieSecure {
			return nil, errors.New("production requires persistent storage")
		}
		service := NewBoardService(NewInMemoryBoardRepository(newBoard(time.Now().UnixMilli())), newInMemoryEventPublisher(), metrics, systemClock{})
		return NewHTTPServer(service, metrics, logger, config), nil
	}
	s := NewHTTPServer(newGamesDB(dbs["games"], metrics), metrics, logger, config)
	s.dbs = dbs
	s.accounts = newAccounts(dbs["accounts"], config.cookieSecure)
	var err error
	s.payments, err = newPayments(dbs["payments"], s.accounts.userID)
	return s, err
}

func run(migrate, grant bool) error {
	config, err := loadConfig()
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: config.logLevel}))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	initCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	dbs, err := openDatabases(initCtx, config.cookieSecure)
	if err != nil {
		return err
	}
	defer dbs.close()
	if migrate && len(dbs) == 0 {
		return errors.New("migration requires database URLs")
	}
	if len(dbs) > 0 {
		for _, domain := range domains {
			if err := schema(initCtx, dbs[domain], domain, migrate); err != nil {
				return fmt.Errorf("%s schema (run -migrate before startup): %w", domain, err)
			}
			if grant {
				if _, err := dbs[domain].ExecContext(initCtx, runtimeGrants[domain]); err != nil {
					return fmt.Errorf("grant runtime role in %s: %w", domain, err)
				}
			}
		}
	}
	if migrate {
		logger.Info("all databases migrated")
		return nil
	}
	app, err := newApplication(config, dbs, logger)
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              config.address,
		Handler:           app.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	go app.service.RunSettlementLoop(ctx, 250*time.Millisecond)
	failures := make(chan error, 1)
	go func() {
		logger.Info("board server listening", "address", config.address, "environment", config.environment, "persistent", len(dbs) > 0)
		failures <- server.ListenAndServe()
	}()
	select {
	case err := <-failures:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}
