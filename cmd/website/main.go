package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"donseba/go-webthings-docs/internal/website"

	track "github.com/savage-software-com/track-client"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run serves the website until the process gets SIGINT or SIGTERM, then
// finishes the requests in progress and sends the visits that still wait.
func run() error {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}

	// Track counts the visits on the server, with the token of
	// gowebthings.com; without TRACK_TOKEN, as in development, it counts
	// nothing. TRACK_CLIENT_IP_HEADER names the header that holds the
	// visitor's address, such as CF-Connecting-IP behind Cloudflare; else
	// TRACK_TRUSTED_PROXIES names the proxies in front of the site,
	// comma-separated, whose X-Forwarded-For gives it.
	tracker, err := track.New(track.Config{
		Token:          os.Getenv("TRACK_TOKEN"),
		SiteName:       "go-webthings docs",
		ClientIP:       clientIP(os.Getenv("TRACK_CLIENT_IP_HEADER")),
		TrustedProxies: list(os.Getenv("TRACK_TRUSTED_PROXIES")),
		OptOutDomain:   "gowebthings.com",
	})
	if err != nil {
		return err
	}

	options := website.Options{}
	if tracker.Enabled() {
		options.OptOutURL = track.DefaultOptOutPath
	}

	server := &http.Server{
		Addr:              addr,
		Handler:           countNavigations(tracker, website.NewRouterWith(options)),
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("go-webthings website listening on %s", addr)
	log.Printf("website:     http://rocketweb.nl%s || http://www.rocketweb.nl%s ", addr, addr)
	log.Printf("local docs:     http://docs.rocketweb.nl%s/go-partial", addr)
	log.Printf("local showcase: http://showcase.rocketweb.nl%s/go-partial", addr)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	stopped := make(chan struct{})

	go func() {
		defer close(stopped)

		<-ctx.Done()

		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := server.Shutdown(shutdown); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()

	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	<-stopped

	closing, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	return tracker.Close(closing)
}
