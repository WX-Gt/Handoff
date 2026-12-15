package main

func (d *database) query(s string, args ...string) ([][]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.queryLocked(s, args...)
}

type statement struct {
	sql  string
	args []string
}

// Hold the connection lock across the entire write, including rollback.
func (d *database) batch(stmts ...statement) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, err := d.queryLocked("BEGIN IMMEDIATE"); err != nil {
		return err
	}
	for _, s := range stmts {
		if _, err := d.queryLocked(s.sql, s.args...); err != nil {
			d.queryLocked("ROLLBACK")
			return err
		}
	}
	_, err := d.queryLocked("COMMIT")
	if err != nil {
		d.queryLocked("ROLLBACK")
	}
	return err
}
