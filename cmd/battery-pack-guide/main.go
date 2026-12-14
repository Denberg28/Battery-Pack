package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Denberg28/Battery-Pack/internal/launcher"
	"github.com/Denberg28/Battery-Pack/internal/server"
	"github.com/Denberg28/Battery-Pack/internal/storage"
	"github.com/Denberg28/Battery-Pack/web"
)

/* Lifecycle — CLI defaults and version metadata
   Version is overridden at build time via -ldflags "-X main.Version=...".
   Keep defaultShutdownGrace >= 3s so browser reloads never trigger auto-exit. */

var Version = "0.1.0-dev"

const defaultShutdownGrace = 5 * time.Second

func main() {
	port := flag.Int("port", 0, "Local loopback port (0 chooses an available ephemeral port)")
	dataDir := flag.String("data-dir", "", "Override local offline storage directory")
	noBrowser := flag.Bool("no-browser", false, "Do not auto-open browser/Edge window")
	noAutoExit := flag.Bool("no-auto-exit", false, "Keep server alive after all browser windows close")
	showVersion := flag.Bool("version", false, "Print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("Battery Pack Builder Guide %s\n", Version)
		return
	}

	store, err := storage.Open(*dataDir)
	if err != nil {
		log.Fatalf("failed to initialize local storage: %v", err)
	}

	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("failed to bind loopback address %s: %v", addr, err)
	}
	actualURL := fmt.Sprintf("http://%s", listener.Addr().String())

	shutdownCh := make(chan struct{}, 1)
	autoExit := !*noAutoExit && !*noBrowser

	srv := server.New(server.Config{
		Version:       Version,
		Store:         store,
		StaticFS:      web.Assets,
		AutoExit:      autoExit,
		ShutdownGrace: defaultShutdownGrace,
		OnShutdown: func() {
			select {
			case shutdownCh <- struct{}{}:
			default:
			}
		},
	})

	httpServer := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		if err := httpServer.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server error: %v", err)
		}
	}()

	log.Printf("Battery Pack Builder Guide %s listening on %s (storage: %s)", Version, actualURL, store.FilePath())

	if !*noBrowser {
		if err := launcher.OpenAppWindow(actualURL); err != nil {
			log.Printf("warning: could not launch browser automatically (%v); open %s manually", err, actualURL)
		}
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	select {
	case <-sigCh:
		log.Printf("signal received; shutting down cleanly")
	case <-shutdownCh:
		log.Printf("shutdown requested; exiting cleanly")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}
