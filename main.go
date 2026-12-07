package main

import (
	"context"
	"flag"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"time"

	"zzz_helper/internal/lab"
	"zzz_helper/internal/web"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:34119", "Web / MCP listen address")
	db := flag.String("db", "db/cache.db", "SQLite inventory database")
	conf := flag.String("conf", "conf", "optional catalog YAML overrides")
	frontend := flag.String("web", "frontend/dist", "built React assets")
	python := flag.String("python", "", "Python with OCR and battle-record dependencies")
	access := web.Access{Token: os.Getenv("ZZZ_MCP_TOKEN")}
	flag.Func("allow-client", "Trusted client IP for token-free access (repeatable, default: this host only)", func(value string) error {
		ip, err := netip.ParseAddr(value)
		if err != nil {
			return err
		}
		access.Clients = append(access.Clients, ip.Unmap().WithZone(""))
		return nil
	})
	flag.Parse()
	if _, _, err := net.SplitHostPort(*listen); err != nil {
		log.Fatal(err)
	}
	c, err := lab.LoadCatalog(*conf)
	if err != nil {
		log.Fatal(err)
	}
	store, err := lab.Open(*db)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	svc := lab.NewService(store, c, *python)
	profiles, err := lab.OpenProfiles(svc)
	if err != nil {
		log.Fatal(err)
	}
	defer profiles.Close()
	srv := &http.Server{Addr: *listen, Handler: web.New(profiles, *frontend, access), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	log.Printf("Web http://%s/    MCP http://%s/mcp", *listen, *listen)
	if err = srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
