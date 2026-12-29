package apppath

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfigPathFreshInstall(t *testing.T) {
	home := t.TempDir()
	got := defaultConfigPath("linux", "", home)
	want := filepath.Join(home, ".config", DirName)
	if got != want {
		t.Fatalf("defaultConfigPath() = %q, want %q", got, want)
	}
	if _, err := os.Stat(want); !os.IsNotExist(err) {
		t.Fatalf("fresh lookup must not create %s: err=%v", want, err)
	}
}

func TestDefaultConfigPathMigratesLegacyDirectoryAndDB(t *testing.T) {
	home := t.TempDir()
	legacy := filepath.Join(home, ".config", LegacyDirName)
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{LegacyDBName, LegacyDBName + "-wal", LegacyDBName + "-shm"} {
		if err := os.WriteFile(filepath.Join(legacy, name), []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	got := defaultConfigPath("linux", "", home)
	want := filepath.Join(home, ".config", DirName)
	if got != want {
		t.Fatalf("defaultConfigPath() = %q, want %q", got, want)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("legacy dir should have been moved: err=%v", err)
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if _, err := os.Stat(filepath.Join(want, DBName+suffix)); err != nil {
			t.Fatalf("missing migrated %s: %v", DBName+suffix, err)
		}
	}
}

func TestDefaultConfigPathUsesExistingNewDirAndRenamesLegacyDBInside(t *testing.T) {
	home := t.TempDir()
	base := filepath.Join(home, ".config")
	newDir := filepath.Join(base, DirName)
	legacyDir := filepath.Join(base, LegacyDirName)
	for _, dir := range []string{newDir, legacyDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(newDir, LegacyDBName), []byte("db"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 新目录已存在时不搬动旧目录里的其它文件。
	if err := os.WriteFile(filepath.Join(legacyDir, "marker"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := defaultConfigPath("linux", "", home)
	if got != newDir {
		t.Fatalf("defaultConfigPath() = %q, want %q", got, newDir)
	}
	if _, err := os.Stat(filepath.Join(newDir, DBName)); err != nil {
		t.Fatalf("legacy DB inside new dir not renamed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacyDir, "marker")); err != nil {
		t.Fatalf("legacy dir must remain untouched when new dir already exists: %v", err)
	}
}

func TestDefaultConfigPathWindowsUsesLocalAppData(t *testing.T) {
	local := t.TempDir()
	got := defaultConfigPath("windows", local, filepath.Join(local, "profile"))
	want := filepath.Join(local, DirName)
	if got != want {
		t.Fatalf("defaultConfigPath() = %q, want %q", got, want)
	}
}
