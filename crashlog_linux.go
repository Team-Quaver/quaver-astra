//go:build linux

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// installCrashLog 把进程的 stderr 抄一份到磁盘。Go 的 panic 栈、运行时对
// SIGSEGV 的转储（包括 “signal arrived during cgo execution” 那种 GTK 里的
// 崩溃）、GTK/GSK 的 warning 都写到 fd 2 上，所以终端里能看到的东西这里都
// 有：终端滚掉了、从桌面图标启动、或者程序被系统收走之后，日志仍留着。
//
// fd 2 直接指向文件，写入是同步的：进程崩在任何一个 goroutine 上，转储都
// 已经落盘。终端另外用一个镜像 goroutine 尽力回放，所以正常使用时屏幕照旧。
// 文件每次启动重写（只保最近一次），路径在启动时打印到 stderr。
// QUAVER_LOG_DIR 可改目录。
func installCrashLog() string {
	dir := os.Getenv("QUAVER_LOG_DIR")
	if dir == "" {
		if base, err := os.UserCacheDir(); err == nil {
			dir = filepath.Join(base, "quaver-astra", "logs")
		} else {
			dir = os.TempDir()
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ""
	}
	path := filepath.Join(dir, "run.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
	if err != nil {
		return ""
	}

	// 记住真正的终端，然后把 fd 2 换成日志文件。
	termFd, err := syscall.Dup(2)
	if err != nil {
		_ = f.Close()
		return ""
	}
	// 用 dup3 而不是 dup2：arm64/loong64/riscv64 的内核没有 dup2 系统调用，
	// Go 的 syscall 包在这些架构上也不导出 Dup2，CI 交叉编译 linux/arm64、
	// loong64 会直接报 undefined: syscall.Dup2。flags=0 时两者等价，唯一
	// 区别是 dup3 在 oldfd == newfd 时返回 EINVAL，所以先挡掉日志文件刚好
	// 落在 fd 2 上的退化情况（启动时 stderr 已关闭）。
	logFd := int(f.Fd())
	if logFd != 2 {
		if err := syscall.Dup3(logFd, 2, 0); err != nil {
			_ = f.Close()
			_ = syscall.Close(termFd)
			return ""
		}
	}
	term := os.NewFile(uintptr(termFd), "stderr")

	// 打印路径走已经换过的 fd 2，所以终端和文件里都有。
	fmt.Fprintf(os.Stderr, "quaver-astra: 日志写入 %s\n", path)

	// 终端镜像：尽力而为。崩溃时这个 goroutine 可能来不及跑，但文件是
	// 同步写的，不会被它拖累。fd 2 本来就是日志文件时没有终端可镜像，
	// 继续读回自己只会把日志写花。
	if logFd != 2 {
		go func() {
			var off int64
			buf := make([]byte, 32*1024)
			for {
				n, _ := f.ReadAt(buf, off)
				if n > 0 {
					off += int64(n)
					_, _ = term.Write(buf[:n])
				}
				time.Sleep(80 * time.Millisecond)
			}
		}()
	}
	return path
}
