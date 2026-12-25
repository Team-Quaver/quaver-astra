package sqlitecore

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// TestCMakeBackslashPath configures the C of the module's Kotlin as
// Android's Gradle plugin does, with the SDK's CMake and the NDK's
// toolchain, given its downloads directory with backslashes, as a Windows
// host writes it: CMake 3.22, the SDK's, read them as escapes (#4230).
// The amalgamation is in place, so nothing downloads.
func TestCMakeBackslashPath(t *testing.T) {
	sdk := androidSDK()
	cmake := sdkCMake(sdk)
	if cmake == "" {
		t.Skip("no CMake in the Android SDK")
	}
	tmp := t.TempDir()
	put := func(dir string) {
		dir = filepath.Join(dir, "sqlite-amalgamation-3530400")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "sqlite3.c"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// On Windows the directory's own path has backslashes. Elsewhere a
	// backslash is a name's character: the downloads directory is
	// tmp\sqlite, with the amalgamation both in a directory of that name,
	// which CMake finds without converting the path, and in tmp/sqlite.
	downloads := filepath.Join(tmp, "sqlite")
	put(downloads)
	if runtime.GOOS != "windows" {
		downloads = tmp + `\sqlite`
		put(downloads)
	}
	args := []string{"-S", filepath.Join("kotlin", "src", "main", "c"), "-B", filepath.Join(tmp, "build"),
		"-G", "Ninja", "-DCMAKE_MAKE_PROGRAM=" + filepath.Join(filepath.Dir(cmake), "ninja"+exe()),
		"-DSQLITE_DOWNLOADS=" + downloads}
	if ndk := androidNDK(sdk); ndk != "" {
		args = append(args, "-DCMAKE_TOOLCHAIN_FILE="+filepath.Join(ndk, "build", "cmake", "android.toolchain.cmake"),
			"-DANDROID_ABI=arm64-v8a", "-DANDROID_PLATFORM=android-26")
	} else if runtime.GOOS == "windows" {
		t.Skip("no NDK, to compile with on Windows")
	} else {
		args = append(args, "-DANDROID_ABI=arm64-v8a")
	}
	out, err := exec.Command(cmake, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", cmake, strings.Join(args, " "), err, out)
	}
}

func androidSDK() string {
	home, _ := os.UserHomeDir()
	for _, d := range []string{os.Getenv("ANDROID_HOME"), os.Getenv("ANDROID_SDK_ROOT"),
		filepath.Join(home, "Library", "Android", "sdk"), filepath.Join(home, "Android", "Sdk"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Android", "Sdk")} {
		if d != "" {
			if _, err := os.Stat(filepath.Join(d, "cmake")); err == nil {
				return d
			}
		}
	}
	return ""
}

// sdkCMake returns the SDK's CMake that Android's Gradle plugin picks by
// default, 3.22.1, else the oldest, or "".
func sdkCMake(sdk string) string {
	if sdk == "" {
		return ""
	}
	found, _ := filepath.Glob(filepath.Join(sdk, "cmake", "*", "bin", "cmake"+exe()))
	sort.Strings(found)
	for _, p := range found {
		if filepath.Base(filepath.Dir(filepath.Dir(p))) == "3.22.1" {
			return p
		}
	}
	if len(found) == 0 {
		return ""
	}
	return found[0]
}

func androidNDK(sdk string) string {
	for _, d := range []string{os.Getenv("ANDROID_NDK_HOME"), os.Getenv("ANDROID_NDK_LATEST_HOME")} {
		if d != "" {
			return d
		}
	}
	found, _ := filepath.Glob(filepath.Join(sdk, "ndk", "*"))
	sort.Strings(found)
	if len(found) == 0 {
		return ""
	}
	return found[len(found)-1]
}

func exe() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}
