package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// serve runs the HTTP server on $SERVERPORT until it receives SIGINT or
// SIGTERM, then shuts down gracefully, waiting for in-flight background tasks
// to finish before returning.
func (app *Application) serve() error {
	srv := &http.Server{
		Addr:              ":" + app.Config.ServerPort,
		Handler:           app.routes(),
		IdleTimeout:       time.Minute,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute, // uploads arrive in later slices
		WriteTimeout:      5 * time.Minute,
	}

	if app.River != nil {
		if err := app.River.Start(context.Background()); err != nil {
			return err
		}
	}
	cableCtx, stopCable := context.WithCancel(context.Background())
	defer stopCable()
	app.startCable(cableCtx)

	shutdownError := make(chan error)

	go func() {
		quit := make(chan os.Signal, 1)
		signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
		s := <-quit

		app.Logger.Info("caught signal", "signal", s.String())

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		err := srv.Shutdown(ctx)
		if err != nil {
			shutdownError <- err
		}
		if app.River != nil {
			if err := app.River.Stop(ctx); err != nil {
				app.Logger.Error("stop job queue", "err", err)
			}
		}

		app.Logger.Info("completed background tasks", "addr", srv.Addr)

		app.Wg.Wait()
		shutdownError <- nil
	}()

	app.Logger.Info("starting server", "addr", srv.Addr, "deployment", app.Config.Deployment,
		"version", app.Config.BuildVersion)

	err := srv.ListenAndServe()
	if !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	err = <-shutdownError
	if err != nil {
		return err
	}

	app.Logger.Info("stopped server", "addr", srv.Addr)

	return nil
}
