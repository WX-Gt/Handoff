package localfolder

import (
	"errors"
	"fmt"
	"os"

	"syscall"
)

func fixedVolume(string) bool { return true }
func Pick(string, string, string) (string, error) {
	return "", errors.New("请从本机 Windows 客户端选择文件夹")
}
func Identity(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	st := info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%x:%x", st.Dev, st.Ino), nil
}
