package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"time"

	"zzz_helper/frontend"
	"zzz_helper/internal/lab"
	"zzz_helper/internal/web"
)

const defaultListen = "127.0.0.1:34119"

func listenAddress(value string) (string, error) {
	host, port, err := net.SplitHostPort(value)
	if err != nil {
		return "", err
	}
	if host == "localhost" {
		host = "127.0.0.1"
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || ip.Unmap().IsUnspecified() {
		return "", fmt.Errorf("监听地址须为 localhost 或指定网卡的 IP，不能监听所有网卡")
	}
	return net.JoinHostPort(ip.String(), port), nil
}

func main() {
	listen := flag.String("listen", defaultListen, "Web / MCP listen address (localhost or a specific IP)")
	db := flag.String("db", "db/cache.db", "SQLite inventory database")
	conf := flag.String("conf", "conf", "optional catalog YAML overrides")
	webDir := flag.String("web", "", "optional directory overriding the built-in web application")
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
	addr, err := listenAddress(*listen)
	if err != nil {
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
	svc := lab.NewService(store, c)
	profiles, err := lab.OpenProfiles(svc)
	if err != nil {
		log.Fatal(err)
	}
	defer profiles.Close()
	assets := frontend.Assets()
	if *webDir != "" {
		assets = os.DirFS(*webDir)
	}
	srv := &http.Server{Addr: addr, Handler: web.New(profiles, assets, access), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	log.Printf("Web http://%s/    MCP http://%s/mcp", addr, addr)
	if err = srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
