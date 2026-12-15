package main

import (
	"database/sql"
	_ "modernc.org/sqlite"
	"sync"
)

type database struct {
	mu   sync.Mutex
	conn *sql.DB
}

func openDB(path string) (*database, error) {
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// batch holds d.mu across the transaction on this single connection.
	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)
	d := &database{conn: conn}
	for _, stmt := range []string{"PRAGMA journal_mode=WAL", "PRAGMA busy_timeout=5000", "CREATE TABLE IF NOT EXISTS tasks(id TEXT PRIMARY KEY,payload TEXT NOT NULL)"} {
		if _, err = conn.Exec(stmt); err != nil {
			conn.Close()
			return nil, err
		}
	}
	return d, nil
}
func (d *database) Close() { d.mu.Lock(); defer d.mu.Unlock(); d.conn.Close() }
func (d *database) queryLocked(q string, args ...string) ([][]byte, error) {
	values := make([]any, len(args))
	for i, v := range args {
		values[i] = v
	}
	rows, err := d.conn.Query(q, values...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][]byte
	for rows.Next() {
		var value []byte
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, rows.Err()
}
