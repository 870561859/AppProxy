package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sort"
	"strconv"

	"appproxy/internal/engine"
	"appproxy/internal/process"
)

type values []string

func (v *values) String() string     { return fmt.Sprint([]string(*v)) }
func (v *values) Set(s string) error { *v = append(*v, s); return nil }

func run() error {
	var apps, targets values
	flag.Var(&apps, "app", "absolute executable path (repeatable)")
	flag.Var(&targets, "pid", "root process ID (repeatable)")
	proxy := flag.String("proxy", "127.0.0.1:7890", "SOCKS5 host:port")
	username := flag.String("username", "", "SOCKS5 username")
	bypass := flag.Bool("bypass-lan", true, "bypass private IPv4 and link-local addresses")
	tlsName := flag.Bool("tls-name", true, "use the TLS ClientHello hostname for SOCKS5 domain resolution")
	list := flag.Bool("list", false, "list running processes and parents")
	diagnose := flag.Bool("diagnose", false, "check upstream and report existing target TCP connections without loading the driver")
	reconnect := flag.Bool("reconnect-existing", false, "after starting, close only selected pre-existing external IPv4 TCP connections (interrupts requests)")
	driver := flag.String("driver-dir", "", "directory containing WinDivert files")
	flag.Parse()
	if *list {
		table, err := process.Snapshot()
		if err != nil {
			return err
		}
		ids := make([]int, 0, len(table))
		for pid := range table {
			ids = append(ids, int(pid))
		}
		sort.Ints(ids)
		fmt.Println("PID\tPPID\tEXE")
		for _, id := range ids {
			p := table[uint32(id)]
			fmt.Printf("%d\t%d\t%s\n", p.PID, p.Parent, p.Name)
		}
		return nil
	}
	var pids []uint32
	for _, value := range targets {
		pid, err := strconv.ParseUint(value, 10, 32)
		if err != nil {
			return fmt.Errorf("invalid PID %q", value)
		}
		pids = append(pids, uint32(pid))
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	cfg := engine.Config{Apps: apps, PIDs: pids, Proxy: *proxy, Username: *username, Password: os.Getenv("APPPROXY_SOCKS_PASSWORD"), BypassLAN: *bypass, ResolveTLSName: *tlsName, DriverDir: *driver, Log: func(message string) { log.Print(message) }}
	if *diagnose {
		return engine.Diagnose(ctx, cfg)
	}
	session, err := engine.Start(ctx, cfg)
	if err != nil {
		return err
	}
	if *reconnect {
		closed, failed := session.ReconnectExisting()
		log.Printf("旧外部连接：重置 %d 条，失败 %d 条", closed, failed)
	}
	return session.Wait()
}
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
