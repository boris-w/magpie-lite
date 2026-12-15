// Magpie Lite runs one local AI gateway and its management console.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/boris-w/magpie-lite/internal/config"
	"github.com/boris-w/magpie-lite/internal/console"
	"github.com/boris-w/magpie-lite/internal/gateway"
)

var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Magpie Lite:", err)
		os.Exit(1)
	}
}

func run() error {
	if info, ok := debug.ReadBuildInfo(); ok && version == "dev" && info.Main.Version != "" && info.Main.Version != "(devel)" {
		version = info.Main.Version
	}
	port := flag.Int("port", 3426, "local HTTP port")
	file := flag.String("config", "", "config file (default: user config directory/magpie-lite/config.json)")
	link := flag.Bool("url", false, "print the private console URL and exit")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println("Magpie Lite", version)
		return nil
	}
	if flag.NArg() != 0 || *port < 1 || *port > 65535 {
		return errors.New("expected -port 1..65535, see -help")
	}
	if *file == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		*file = filepath.Join(dir, "magpie-lite", "config.json")
	}
	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	if *link {
		if _, err := os.Stat(*file); err != nil {
			return err
		}
	}
	store, err := config.Open(*file)
	if err != nil {
		return err
	}
	privateURL := "http://" + addr + "/#" + url.PathEscape(store.Load().AdminKey)
	if *link {
		fmt.Println(privateURL)
		return nil
	}
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	srv := &http.Server{
		Handler:           console.Handler(store, gateway.New(store), version),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Printf("Magpie Lite %s · http://%s/v1\n", version, addr)
	// Avoid putting the administration key in service logs.
	if st, err := os.Stdout.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
		fmt.Println("管理页（仅限本人，请勿分享）", privateURL)
	} else {
		fmt.Println("使用 magpie-lite -url 查看管理链接")
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		grace, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(grace); err != nil {
			return srv.Close()
		}
		if err := <-done; err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	return nil
}
