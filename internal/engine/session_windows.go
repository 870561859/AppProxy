package engine

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"appproxy/internal/process"
	"appproxy/internal/socks5"
	"appproxy/internal/windivert"
)

type Config struct {
	Apps           []string
	PIDs           []uint32
	Proxy          string
	Username       string
	Password       string
	BypassLAN      bool
	ResolveTLSName bool
	DriverDir      string
	Log            func(string)
}

type Stats struct {
	Connections, Active, Uploaded, Downloaded, UnknownOwner uint64
	Matched, BypassedLAN, Failed                            uint64
	Named, StreamErrors                                     uint64
	Tracked                                                 int
}

type Session struct {
	engine      *engine
	cancel      context.CancelFunc
	done        chan struct{}
	err         error
	reconnectMu sync.Mutex
	existing    []windivert.TCPConnection
}

func (s *Session) Done() <-chan struct{}     { return s.done }
func (s *Session) Stop()                     { s.cancel() }
func (s *Session) Wait() error               { <-s.done; return s.err }
func (s *Session) Selected() map[uint32]bool { return s.engine.matcher.Selected() }
func (s *Session) Stats() Stats {
	e := s.engine
	return Stats{Connections: e.connections.Load(), Active: e.active.Load(), Uploaded: e.uploaded.Load(), Downloaded: e.downloaded.Load(), UnknownOwner: e.unknown.Load(), Matched: e.matched.Load(), BypassedLAN: e.bypassed.Load(), Failed: e.failed.Load(), Named: e.named.Load(), StreamErrors: e.streamErrors.Load(), Tracked: len(e.matcher.Selected())}
}

func Start(parent context.Context, cfg Config) (*Session, error) {
	return start(parent, cfg, nil)
}

func Diagnose(parent context.Context, cfg Config) error {
	matcher, err := prepare(parent, cfg)
	if err != nil {
		return err
	}
	matcher.Close()
	return nil
}

func prepare(parent context.Context, cfg Config) (*process.Matcher, error) {
	if len(cfg.Apps)+len(cfg.PIDs) == 0 {
		return nil, fmt.Errorf("请至少添加一个应用或进程")
	}
	host, port, err := net.SplitHostPort(cfg.Proxy)
	if err != nil {
		return nil, fmt.Errorf("SOCKS5 地址格式：%w", err)
	}
	if value, err := strconv.ParseUint(port, 10, 16); host == "" || err != nil || value == 0 {
		return nil, fmt.Errorf("SOCKS5 地址或端口无效")
	}
	if (cfg.Username == "") != (cfg.Password == "") || len(cfg.Username) > 255 || len(cfg.Password) > 255 {
		return nil, fmt.Errorf("SOCKS5 用户名和密码应同时填写，且各自不能超过 255 字节")
	}
	matcher, err := process.NewMatcher(cfg.Apps, cfg.PIDs)
	if err != nil {
		return nil, err
	}
	if err := matcher.Refresh(); err != nil {
		matcher.Close()
		return nil, err
	}
	probeCtx, cancelProbe := context.WithTimeout(parent, 5*time.Second)
	err = socks5.Probe(probeCtx, cfg.Proxy, cfg.Username, cfg.Password)
	cancelProbe()
	if err != nil {
		matcher.Close()
		return nil, fmt.Errorf("SOCKS5 上游检测失败：%w", err)
	}
	if cfg.Log != nil {
		cfg.Log("SOCKS5 握手成功 · " + cfg.Proxy)
		reportExisting(matcher.Selected(), cfg.BypassLAN, cfg.Log)
	}
	return matcher, nil
}

func start(parent context.Context, cfg Config, testFilter func(uint16) string) (*Session, error) {
	matcher, err := prepare(parent, cfg)
	if err != nil {
		return nil, err
	}
	existing := existingExternal(matcher.Selected())
	if cfg.DriverDir == "" {
		exe, err := os.Executable()
		if err != nil {
			matcher.Close()
			return nil, err
		}
		cfg.DriverDir = filepath.Dir(exe)
	}
	api, err := windivert.Load(cfg.DriverDir)
	if err != nil {
		matcher.Close()
		return nil, err
	}
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4zero})
	if err != nil {
		api.Unload()
		matcher.Close()
		return nil, err
	}
	e := &engine{api: api, matcher: matcher, routes: newRoutes(), proxy: cfg.Proxy, username: cfg.Username, password: cfg.Password, port: uint16(listener.Addr().(*net.TCPAddr).Port), bypassLAN: cfg.BypassLAN, resolveTLSName: cfg.ResolveTLSName, logger: cfg.Log}
	socket, err := api.Open("ip and tcp and (event == CONNECT or event == CLOSE)", 3, 5)
	if err != nil {
		listener.Close()
		api.Unload()
		matcher.Close()
		return nil, err
	}
	filter := fmt.Sprintf("ip and tcp and !loopback and (outbound or tcp.DstPort == %d)", e.port)
	if testFilter != nil {
		filter = testFilter(e.port)
	}
	network, err := api.Open(filter, 0, 0)
	if err != nil {
		api.Close(socket)
		listener.Close()
		api.Unload()
		matcher.Close()
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	s := &Session{engine: e, cancel: cancel, done: make(chan struct{}), existing: existing}
	go s.serve(ctx, socket, network, listener)
	return s, nil
}

func (s *Session) serve(ctx context.Context, socket, network uintptr, listener *net.TCPListener) {
	defer close(s.done)
	defer s.cancel()
	e := s.engine
	defer e.matcher.Close()
	defer e.api.Unload()
	defer e.api.Close(socket)
	defer e.api.Close(network)
	var workers, connections sync.WaitGroup
	errs := make(chan error, 3)
	workers.Add(3)
	go func() { defer workers.Done(); errs <- e.socketLoop(socket) }()
	go func() { defer workers.Done(); errs <- e.networkLoop(network) }()
	go func() { defer workers.Done(); errs <- e.acceptLoop(ctx, listener, &connections) }()
	e.report("代理已启动 · IPv4 TCP · %s", e.proxy)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case err := <-errs:
			if ctx.Err() == nil {
				s.err = err
			}
			s.cancel()
		case now := <-ticker.C:
			if err := e.matcher.Refresh(); err != nil {
				e.report("进程刷新失败：%v", err)
			}
			e.routes.reap(now)
		}
	}
	listener.Close()
	e.api.Shutdown(socket, 3)
	e.api.Shutdown(network, 3)
	workers.Wait()
	connections.Wait()
	e.report("代理已停止 · %d 个连接 · 上传 %d B · 下载 %d B", e.connections.Load(), e.uploaded.Load(), e.downloaded.Load())
}
