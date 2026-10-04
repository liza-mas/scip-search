package aggregate

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/scip-code/scip/bindings/go/scip"
	"google.golang.org/protobuf/proto"

	runtimecontract "scip-search/internal/runtime"
)

func TestRerootReplacesOnlyProjectRoot(t *testing.T) {
	t.Parallel()

	// GIVEN an index with documents, external symbols, tool info, and a root
	worktree := filepath.Join(t.TempDir(), "worktree")
	tests := []struct {
		name        string
		projectRoot string
	}{
		{name: "absolute path", projectRoot: worktree},
		{name: "trailing separator", projectRoot: worktree + string(os.PathSeparator)},
		{name: "file URI", projectRoot: "file://" + filepath.ToSlash(worktree)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			input := singleDocumentIndex("file:///repo", "src/main.ts", targetSymbol, sharedExternal)
			inputPath := writeIndex(t, input)
			outPath := filepath.Join(t.TempDir(), "out.scip")

			// WHEN
			err := Reroot(RerootOptions{IndexPath: inputPath, ProjectRoot: test.projectRoot, OutPath: outPath})

			// THEN
			if err != nil {
				t.Fatalf("Reroot() error = %v", err)
			}
			output := readIndex(t, outPath)
			if got, want := output.GetMetadata().GetProjectRoot(), "file://"+filepath.ToSlash(worktree); got != want {
				t.Fatalf("project_root = %q, want %q", got, want)
			}
			output.Metadata.ProjectRoot = input.Metadata.ProjectRoot
			if !proto.Equal(output, input) {
				t.Fatalf("output apart from project_root = %v, want %v", output, input)
			}
		})
	}
}

func TestRerootCreatesMetadataWhenAbsent(t *testing.T) {
	t.Parallel()

	input := indexWithTool("scip-go", "main.go", targetSymbol)
	input.Metadata = nil
	inputPath := writeIndex(t, input)
	outPath := filepath.Join(t.TempDir(), "out.scip")

	err := Reroot(RerootOptions{IndexPath: inputPath, ProjectRoot: "/worktree", OutPath: outPath})

	if err != nil {
		t.Fatalf("Reroot() error = %v", err)
	}
	if got := readIndex(t, outPath).GetMetadata().GetProjectRoot(); got != "file:///worktree" {
		t.Fatalf("project_root = %q, want file:///worktree", got)
	}
}

func TestRerootRejectsOutputThatResolvesToInput(t *testing.T) {
	t.Parallel()

	// GIVEN an output path spelled differently from the input path
	inputPath := writeIndex(t, singleDocumentIndex("file:///repo", "main.ts", targetSymbol, ""))
	original, err := os.ReadFile(inputPath)
	if err != nil {
		t.Fatalf("read input: %v", err)
	}
	outPath := filepath.Join(filepath.Dir(inputPath), ".", filepath.Base(inputPath))

	// WHEN
	err = Reroot(RerootOptions{IndexPath: inputPath, ProjectRoot: "/worktree", OutPath: outPath})

	// THEN
	if err == nil || !IsValidationError(err) || !strings.Contains(err.Error(), "--out must not resolve") {
		t.Fatalf("Reroot() error = %v, want --out collision validation error", err)
	}
	assertFileBytes(t, inputPath, original)
}

func TestRerootLeavesExistingOutputUnchangedOnInvalidInput(t *testing.T) {
	t.Parallel()

	inputPath := filepath.Join(t.TempDir(), "invalid.scip")
	if err := os.WriteFile(inputPath, []byte("not scip"), 0o600); err != nil {
		t.Fatalf("write input: %v", err)
	}
	outPath := filepath.Join(t.TempDir(), "out.scip")
	original := []byte("keep me")
	if err := os.WriteFile(outPath, original, 0o600); err != nil {
		t.Fatalf("write existing output: %v", err)
	}

	err := Reroot(RerootOptions{IndexPath: inputPath, ProjectRoot: "/worktree", OutPath: outPath})

	var failure runtimecontract.Failure
	if !errors.As(err, &failure) || failure.Status() != runtimecontract.StatusIndexLoad {
		t.Fatalf("Reroot() error = %v, want index load failure", err)
	}
	assertFileBytes(t, outPath, original)
}

func TestParseRerootArgs(t *testing.T) {
	t.Parallel()

	valid := []string{"--index", "in.scip", "--project-root", "/worktree", "--out", "out.scip"}
	options, err := ParseRerootArgs(valid)
	if err != nil {
		t.Fatalf("ParseRerootArgs(%v) error = %v", valid, err)
	}
	if want := (RerootOptions{IndexPath: "in.scip", ProjectRoot: "/worktree", OutPath: "out.scip"}); options != want {
		t.Fatalf("ParseRerootArgs(%v) = %+v, want %+v", valid, options, want)
	}

	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "missing index", args: []string{"--project-root", "/worktree", "--out", "out.scip"}, want: "missing --index"},
		{name: "missing project root", args: []string{"--index", "in.scip", "--out", "out.scip"}, want: "missing --project-root"},
		{name: "missing out", args: []string{"--index", "in.scip", "--project-root", "/worktree"}, want: "missing --out"},
		{name: "relative project root", args: []string{"--index", "in.scip", "--project-root", "worktree", "--out", "out.scip"}, want: "--project-root must be absolute"},
		{name: "dangling value", args: []string{"--index", "in.scip", "--out", "out.scip", "--project-root"}, want: "--project-root requires a value"},
		{name: "flag as value", args: []string{"--index", "--out", "out.scip"}, want: "--index requires a value"},
		{name: "duplicate flag", args: []string{"--index", "a.scip", "--index", "b.scip"}, want: "--index can only be provided once"},
		{name: "unknown flag", args: append(slices.Clone(valid), "--root", "."), want: "reroot only accepts"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := ParseRerootArgs(test.args)

			if err == nil || !IsValidationError(err) || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("ParseRerootArgs(%v) error = %v, want validation containing %q", test.args, err, test.want)
			}
		})
	}
}

func readIndex(t *testing.T, path string) *scip.Index {
	t.Helper()

	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read index: %v", err)
	}
	index := &scip.Index{}
	if err := proto.Unmarshal(payload, index); err != nil {
		t.Fatalf("unmarshal index: %v", err)
	}
	return index
}

func assertFileBytes(t *testing.T, path string, want []byte) {
	t.Helper()

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s bytes = %q, want unchanged %q", path, got, want)
	}
}
