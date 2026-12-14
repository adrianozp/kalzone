package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/adrianozp/kalzone/internal/remediator"
)

var Version = "dev"

func main() {
	cfg, err := remediator.LoadConfig()
	if err != nil {
		log.Fatal(err)
	}
	app, queue, handler := remediator.Build(cfg)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := app.Recover(ctx); err != nil {
		log.Printf("incidents left open by an earlier run not closed: %v", err)
	}
	server := &http.Server{Addr: cfg.Addr, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go listen(server)
	log.Printf("remediator %s listening on %s", Version, cfg.Addr)
	queue.Work(ctx, app.Handle)
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	server.Shutdown(shutdown)
}

func listen(s *http.Server) {
	if err := s.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
