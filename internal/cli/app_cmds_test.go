package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCrashLinesFor(t *testing.T) {
	lines := []string{
		"11-28 19:17:25.976  2539  2539 F libc    : Fatal signal 6 (SIGABRT) in tid 2539 (init)",
		"11-30 15:10:01.100  8123  8123 E AndroidRuntime: FATAL EXCEPTION: main",
		"11-30 15:10:01.100  8123  8123 E AndroidRuntime: Process: com.example.app, PID: 8123",
		"11-30 15:10:01.100  8123  8123 E AndroidRuntime: java.lang.IllegalStateException: boom",
		"11-30 15:12:00.000  9001  9001 E AndroidRuntime: Process: com.other, PID: 9001",
	}
	got := crashLinesFor(lines, "com.example.app")
	if !reflect.DeepEqual(got, lines[1:4]) {
		t.Fatalf("got %q", got)
	}
	if got := crashLinesFor(lines, "com.missing"); len(got) != 0 {
		t.Fatalf("got %q", got)
	}
	if got := crashLinesFor(lines, "com.example"); len(got) != 0 {
		t.Fatalf("a package prefix must not match: %q", got)
	}
}

func TestFindAppModule(t *testing.T) {
	write := func(root, rel, body string) {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	write(root, "build.gradle.kts", "plugins {\n    alias(libs.plugins.androidApplication) apply false\n}\n")
	write(root, "androidApp/build.gradle.kts", "plugins {\n    alias(libs.plugins.androidApplication)\n}\n")
	write(root, "shared/build.gradle.kts", "plugins {\n    alias(libs.plugins.androidLibrary)\n}\n")
	write(root, "androidApp/build/tmp/build.gradle", "apply plugin: 'com.android.application'\n")
	if got, err := findAppModule(root); err != nil || got != ":androidApp" {
		t.Fatalf("got %q, %v", got, err)
	}
	write(root, "apps/wear/build.gradle", "apply plugin: 'com.android.application'\n")
	if _, err := findAppModule(root); err == nil {
		t.Fatal("two application modules should need --module")
	}
	write(root, "app/build.gradle.kts", "plugins { id(\"com.android.application\") }\n")
	if got, err := findAppModule(root); err != nil || got != ":app" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestLogsHintKeepsExplicitDevice(t *testing.T) {
	r := runResult{Package: "com.example.app", deviceFlag: "work phone"}
	if got := r.Text(); !strings.Contains(got, "pocketwire logs com.example.app -d 'work phone'") {
		t.Fatalf("logs command lost the selected device: %s", got)
	}
}
