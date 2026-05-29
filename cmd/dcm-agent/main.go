package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/machacekondra/dcm/agent"
)

func main() {
	serverAddr := flag.String("server", "localhost:9000", "Server gRPC address")
	environment := flag.String("environment", "", "Environment this agent manages")
	serviceTypes := flag.String("service-types", "", "Comma-separated list of service types (e.g. vm,container,cluster)")
	credentialsFile := flag.String("credentials-file", "", "Path to credentials file (JSON key-value pairs)")
	flag.Parse()

	if *environment == "" {
		fmt.Fprintln(os.Stderr, "error: --environment flag is required")
		os.Exit(1)
	}
	if *serviceTypes == "" {
		fmt.Fprintln(os.Stderr, "error: --service-types flag is required (e.g. vm,container,cluster)")
		os.Exit(1)
	}

	types := strings.Split(*serviceTypes, ",")
	for i := range types {
		types[i] = strings.TrimSpace(types[i])
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg := &agent.Config{
		ServerAddr:      *serverAddr,
		Environment:     *environment,
		ServiceTypes:    types,
		CredentialsFile: *credentialsFile,
	}

	a := agent.New(cfg, logger)

	if err := a.Start(); err != nil {
		logger.Error("agent failed to start", "error", err)
		os.Exit(1)
	}

	// Wait for shutdown signal.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	logger.Info("shutting down...")
	a.Shutdown()
}
