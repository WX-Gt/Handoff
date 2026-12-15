package wire

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

func Materialize(root *os.Root, files map[string]string) error {
	for name, text := range files {
		path := filepath.FromSlash(name)
		if !filepath.IsLocal(path) || strings.ContainsAny(name, "\\:") || filepath.ToSlash(filepath.Clean(path)) != name {
			return errors.New("交接路径无效")
		}
		parent := ""
		for _, part := range strings.Split(filepath.Dir(path), string(filepath.Separator)) {
			if part == "." {
				continue
			}
			parent = filepath.Join(parent, part)
			if e := root.Mkdir(parent, 0700); e != nil && !os.IsExist(e) {
				return e
			}
		}
		f, e := root.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		_, e = f.WriteString(text)
		closeErr := f.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
func Load(root *os.Root, names []string) (map[string]string, error) {
	files := map[string]string{}
	total := 0
	for _, name := range names {
		f, e := root.Open(filepath.FromSlash(name))
		if e != nil {
			return nil, e
		}
		st, e := f.Stat()
		if e != nil || !st.Mode().IsRegular() {
			f.Close()
			return nil, errors.New("只读普通文件")
		}
		b, e := io.ReadAll(io.LimitReader(f, (512<<10)+129))
		f.Close()
		if e != nil || len(b) > (512<<10)+128 || !utf8.Valid(b) {
			return nil, fmt.Errorf("请检查 %s 的大小和编码", name)
		}
		total += len(b)
		if total > 8<<20 {
			return nil, errors.New("交接文件超过 8 MiB")
		}
		files[name] = string(b)
	}
	return files, nil
}
