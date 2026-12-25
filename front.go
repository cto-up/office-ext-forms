package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	officeext "github.com/cto-up/office-ext-go"
)

const (
	stopLimit  = 20 * time.Second
	thisDevice = "127.0.0.1:0"
)

// publicAddress is where visitors reach this service, with no slash at the end.
func publicAddress(cfg officeext.Config) (string, error) {
	address := strings.TrimSuffix(cfg.PublicURL, "/")
	if address == "" && cfg.Development {
		address = "http://localhost" + strings.TrimPrefix(cmp.Or(cfg.Address, ":8080"), "127.0.0.1")
	}
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.Path != "" || u.Scheme != "https" && !cfg.Development {
		return "", errors.New("PUBLIC_URL is missing, or is not the https address of this service with nothing after it: the forms are given out there")
	}
	return address, nil
}

// serve answers visitors on /f/, and hands the rest to the kit, whose server
// has no route of ours: it listens on this device only.
func serve(ctx context.Context, cfg officeext.Config, s *service) error {
	at := cmp.Or(cfg.Address, ":8080")
	if cfg.Development && strings.HasPrefix(at, ":") {
		at = "127.0.0.1" + at
	}
	front, err := net.Listen("tcp", at)
	if err != nil {
		return err
	}
	if cfg.Listener, err = net.Listen("tcp", thisDevice); err != nil {
		return errors.Join(err, front.Close())
	}
	kit := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: cfg.Listener.Addr().String()})
	mux := http.NewServeMux()
	mux.Handle(publicPath, s.visitors())
	mux.Handle("/", kit)
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 40 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 16 << 10}

	ctx, stop := context.WithCancel(ctx)
	defer stop()
	ended := make(chan error, 1)
	go func() {
		defer stop()
		ended <- srv.Serve(front)
	}()
	s.log.Info("listening to visitors", "address", front.Addr().String(), "public", s.address)
	err = officeext.Serve(ctx, cfg, s)
	last, cancel := context.WithTimeout(context.Background(), stopLimit)
	defer cancel()
	err = errors.Join(err, srv.Shutdown(last))
	if e := <-ended; !errors.Is(e, http.ErrServerClosed) {
		err = errors.Join(err, fmt.Errorf("the server of visitors: %w", e))
	}
	return err
}
