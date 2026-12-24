package updater

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func writeTestArchive(t *testing.T, dir string) string {
	t.Helper()
	p := filepath.Join(dir, "polaris_test.tar.gz")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	content := []byte("#!/bin/sh\necho polaris\n")
	if err := tw.WriteHeader(&tar.Header{Name: "polaris", Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestExtractPolarisAndChecksum(t *testing.T) {
	dir := t.TempDir()
	archive := writeTestArchive(t, dir)
	out, err := extractPolaris(archive, dir)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "#!/bin/sh\necho polaris\n" {
		t.Errorf("extracted content = %q", string(data))
	}
	fi, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o111 == 0 {
		t.Errorf("extracted binary is not executable: %v", fi.Mode())
	}

	sum := sha256.Sum256(data)
	checksums := hex.EncodeToString(sum[:]) + "  polaris_test.tar.gz\n"
	got, ok := parseChecksums(checksums, "polaris_test.tar.gz")
	if !ok || got != hex.EncodeToString(sum[:]) {
		t.Errorf("checksum parse = %q ok=%v", got, ok)
	}
	actual, err := sha256File(archive)
	if err != nil {
		t.Fatal(err)
	}
	expectFile, _ := os.ReadFile(archive)
	sumFile := sha256.Sum256(expectFile)
	if actual != hex.EncodeToString(sumFile[:]) {
		t.Errorf("sha256File mismatch")
	}

	// Missing polaris binary in archive should error.
	emptyArchive := filepath.Join(dir, "empty.tar.gz")
	f, _ := os.Create(emptyArchive)
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	body := []byte("x")
	_ = tw.WriteHeader(&tar.Header{Name: "readme.txt", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg})
	_, _ = tw.Write(body)
	_ = tw.Close()
	_ = gz.Close()
	_ = f.Close()
	if _, err := extractPolaris(emptyArchive, dir); err == nil {
		t.Errorf("expected error for archive without polaris")
	}
}
