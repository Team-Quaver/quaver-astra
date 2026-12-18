//go:build quaver_crashtest

package main

import "os"

// maybeCrashTest 是开发自检钩子：用 -tags quaver_crashtest 显式构建后，
// QUAVER_CRASH_TEST=1 会在启动时主动崩溃一次，验证崩溃日志能抓到栈。
// 默认构建不包含该代码，不给发布版留下主动崩溃入口。
func maybeCrashTest() {
	if os.Getenv("QUAVER_CRASH_TEST") == "1" {
		var bad *int
		_ = *bad
	}
}
