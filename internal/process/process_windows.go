package process

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var queryImage = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryFullProcessImageNameW")

type Info struct {
	PID, Parent uint32
	Name        string
}

func Snapshot() (map[uint32]Info, error) {
	h, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(h)
	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	result := make(map[uint32]Info)
	err = syscall.Process32First(h, &entry)
	for ; err == nil; err = syscall.Process32Next(h, &entry) {
		result[entry.ProcessID] = Info{entry.ProcessID, entry.ParentProcessID, syscall.UTF16ToString(entry.ExeFile[:])}
	}
	if err != syscall.ERROR_NO_MORE_FILES {
		return nil, fmt.Errorf("Windows process enumeration: %w", err)
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("empty process snapshot")
	}
	return result, nil
}

func Identify(pid uint32, withPath bool) (int64, string, error) {
	h, err := syscall.OpenProcess(0x1000, false, pid) // PROCESS_QUERY_LIMITED_INFORMATION
	if err != nil {
		return 0, "", err
	}
	defer syscall.CloseHandle(h)
	id, ended, err := processTimes(h)
	if err != nil {
		return 0, "", err
	}
	if ended != 0 {
		return 0, "", fmt.Errorf("process %d exited", pid)
	}
	if !withPath {
		return id, "", nil
	}
	buffer := make([]uint16, 32768)
	n := uint32(len(buffer))
	ok, _, callErr := queryImage.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		return id, "", callErr
	}
	return id, syscall.UTF16ToString(buffer[:n]), nil
}

func processTimes(h syscall.Handle) (int64, int64, error) {
	var created, exited, kernel, user syscall.Filetime
	if err := syscall.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		return 0, 0, err
	}
	var ended int64
	if exited.HighDateTime != 0 || exited.LowDateTime != 0 {
		ended = exited.Nanoseconds()
	}
	return created.Nanoseconds(), ended, nil
}

type trackedProcess struct {
	handle  syscall.Handle
	created int64
	ended   int64
}

type Matcher struct {
	mu       sync.Mutex
	paths    map[string]bool
	names    map[string]bool
	tracked  map[uint32]*trackedProcess
	selected map[uint32]int64
	negative map[uint32]int64
	self     uint32
}

func NewMatcher(apps []string, pids []uint32) (*Matcher, error) {
	m := &Matcher{paths: make(map[string]bool), names: make(map[string]bool), tracked: make(map[uint32]*trackedProcess), selected: make(map[uint32]int64), negative: make(map[uint32]int64), self: uint32(os.Getpid())}
	for _, path := range apps {
		if !filepath.IsAbs(path) {
			return nil, fmt.Errorf("application must be an absolute EXE path: %s", path)
		}
		path = strings.ToLower(filepath.Clean(path))
		m.paths[path] = true
		m.names[filepath.Base(path)] = true
	}
	for _, pid := range pids {
		if pid == m.self || pid == 0 {
			m.Close()
			return nil, fmt.Errorf("invalid target PID %d", pid)
		}
		if err := m.track(pid, 0); err != nil {
			m.Close()
			return nil, fmt.Errorf("target PID %d: %w", pid, err)
		}
	}
	return m, nil
}

// A retained handle keeps the process identity available after exit so a child
// that connects immediately after its launcher exits can still be recognized.
func (m *Matcher) track(pid uint32, expected int64) error {
	if _, ok := m.tracked[pid]; ok {
		return nil
	}
	h, err := syscall.OpenProcess(0x1000, false, pid)
	if err != nil {
		return err
	}
	created, ended, err := processTimes(h)
	if err != nil || ended != 0 || (expected != 0 && created != expected) {
		syscall.CloseHandle(h)
		return fmt.Errorf("process %d identity changed or exited", pid)
	}
	m.tracked[pid] = &trackedProcess{handle: h, created: created}
	m.selected[pid] = created
	return nil
}

func (m *Matcher) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for pid, p := range m.tracked {
		syscall.CloseHandle(p.handle)
		delete(m.tracked, pid)
	}
	clear(m.selected)
	clear(m.negative)
}

// Include current descendants and retain their identity even if a parent exits.
func (m *Matcher) Refresh() error {
	table, err := Snapshot()
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.refreshLocked(table)
}

func (m *Matcher) refreshLocked(table map[uint32]Info) error {
	for pid, p := range m.tracked {
		_, ended, err := processTimes(p.handle)
		if err != nil || ended != 0 {
			p.ended = ended
			delete(m.selected, pid)
		}
	}
	children := make(map[uint32][]uint32)
	for pid, info := range table {
		if pid == m.self {
			continue
		}
		children[info.Parent] = append(children[info.Parent], pid)
		if m.names[strings.ToLower(info.Name)] && m.tracked[pid] == nil {
			id, path, err := Identify(pid, true)
			if err == nil && m.paths[strings.ToLower(filepath.Clean(path))] {
				m.track(pid, id)
			}
		}
	}
	queue := make([]uint32, 0, len(m.tracked))
	for pid := range m.tracked {
		queue = append(queue, pid)
	}
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]
		for _, child := range children[parent] {
			if _, known := m.tracked[child]; known {
				continue
			}
			id, _, err := Identify(child, false)
			anchor := m.tracked[parent]
			if err == nil && id >= anchor.created && (anchor.ended == 0 || id <= anchor.ended) {
				if m.track(child, id) == nil {
					queue = append(queue, child)
				}
			}
		}
	}
	for pid, p := range m.tracked {
		if p.ended != 0 {
			syscall.CloseHandle(p.handle)
			delete(m.tracked, pid)
		}
	}
	delete(m.selected, m.self)
	for pid := range m.negative {
		if _, exists := table[pid]; !exists {
			delete(m.negative, pid)
		}
	}
	return nil
}

func (m *Matcher) Matches(pid uint32) bool {
	if pid == 0 || pid == m.self {
		return false
	}
	id, _, err := Identify(pid, false)
	if err != nil {
		return false
	}
	m.mu.Lock()
	selected := m.selected[pid] == id
	negative := m.negative[pid] == id
	m.mu.Unlock()
	if selected {
		return true
	}
	if negative {
		return false
	}
	// The connect may have occurred just after a new child was created.
	if err := m.Refresh(); err != nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.selected[pid] == id {
		return true
	}
	m.negative[pid] = id
	return false
}

// Selected returns a copy of the currently tracked, living process IDs.
func (m *Matcher) Selected() map[uint32]bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make(map[uint32]bool, len(m.selected))
	for pid := range m.selected {
		ids[pid] = true
	}
	return ids
}
