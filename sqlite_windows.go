package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"
)

var lib = syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", "winsqlite3.dll"))
var open = lib.NewProc("sqlite3_open_v2")
var closeDB = lib.NewProc("sqlite3_close")
var prepare = lib.NewProc("sqlite3_prepare_v2")
var bind = lib.NewProc("sqlite3_bind_text")
var step = lib.NewProc("sqlite3_step")
var finalize = lib.NewProc("sqlite3_finalize")
var col = lib.NewProc("sqlite3_column_blob")
var length = lib.NewProc("sqlite3_column_bytes")
var copyColumn = syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", "kernel32.dll")).NewProc("RtlMoveMemory")

type database struct {
	handle uintptr
	mu     sync.Mutex
}

func openDB(path string) (*database, error) {
	if e := lib.Load(); e != nil {
		return nil, e
	}
	if e := copyColumn.Find(); e != nil {
		return nil, e
	}
	p, e := syscall.BytePtrFromString(path)
	if e != nil {
		return nil, e
	}
	var h uintptr
	rc, _, _ := open.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&h)), 2|4|0x10000, 0)
	d := &database{handle: h}
	if rc != 0 {
		if h != 0 {
			d.Close()
		}
		return nil, fmt.Errorf("open sqlite %d", rc)
	}
	for _, s := range []string{"PRAGMA journal_mode=WAL", "CREATE TABLE IF NOT EXISTS tasks(id TEXT PRIMARY KEY,payload TEXT NOT NULL)"} {
		if _, e = d.query(s); e != nil {
			d.Close()
			return nil, e
		}
	}
	return d, nil
}
func (d *database) Close() { d.mu.Lock(); defer d.mu.Unlock(); closeDB.Call(d.handle) }

func (d *database) queryLocked(s string, args ...string) ([][]byte, error) {
	p, e := syscall.BytePtrFromString(s)
	if e != nil {
		return nil, e
	}
	var stmt uintptr
	rc, _, _ := prepare.Call(d.handle, uintptr(unsafe.Pointer(p)), uintptr(len(s)), uintptr(unsafe.Pointer(&stmt)), 0)
	if rc != 0 {
		return nil, fmt.Errorf("prepare sqlite %d", rc)
	}
	defer finalize.Call(stmt)
	for i, arg := range args {
		b := append([]byte(arg), 0)
		rc, _, _ = bind.Call(stmt, uintptr(i+1), uintptr(unsafe.Pointer(&b[0])), uintptr(len(arg)), ^uintptr(0))
		if rc != 0 {
			return nil, fmt.Errorf("bind sqlite %d", rc)
		}
	}
	var out [][]byte
	for {
		rc, _, _ = step.Call(stmt)
		switch rc {
		case 101:
			return out, nil
		case 100:
			ptr, _, _ := col.Call(stmt, 0)
			n, _, _ := length.Call(stmt, 0)
			if n > 0 {
				// SQLite owns this address until the next step. Copy the bytes
				// before advancing, without converting a native address to a Go pointer.
				if ptr == 0 {
					return nil, fmt.Errorf("sqlite returned no data for %d bytes", n)
				}
				value := make([]byte, n)
				copyColumn.Call(uintptr(unsafe.Pointer(&value[0])), ptr, n)
				out = append(out, value)
			} else {
				out = append(out, nil)
			}
		default:
			return nil, fmt.Errorf("step sqlite %d", rc)
		}
	}
}
