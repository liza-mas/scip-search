package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/scip-code/scip/bindings/go/scip"
	"google.golang.org/protobuf/proto"

	"scip-search/internal/cli"
	runtimecontract "scip-search/internal/runtime"
	"scip-search/internal/traversal/traversaltest"
	"scip-search/internal/version"
)

func TestRunSharedInvocationFailuresUseCLIStreamsAndStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{
			name: "no command",
			args: nil,
		},
		{
			name: "unsupported command",
			args: []string{"search", "--index", "repo.scip", "--name", "Supervisor"},
		},
		{
			name: "symbols missing index",
			args: []string{"symbols", "--name", "Supervisor"},
		},
		{
			name: "references missing index",
			args: []string{"references", "--symbol", "scip-go gomod example . pkg/Foo#"},
		},
		{
			name: "implementations missing index",
			args: []string{"implementations", "--symbol", "scip-go gomod example . pkg/Foo#"},
		},
		{
			name: "packages missing index",
			args: []string{"packages", "--prefix", "github.com/example"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var stdout bytes.Buffer
			var stderr bytes.Buffer

			status := run(test.args, &stdout, &stderr)

			if status != runtimecontract.StatusUsage {
				t.Fatalf("run(%v) status = %d, want %d", test.args, status, runtimecontract.StatusUsage)
			}
			if stdout.String() != "" {
				t.Fatalf("stdout = %q, want empty", stdout.String())
			}
			if stderr.String() == "" {
				t.Fatal("stderr is empty, want usage diagnostic")
			}
		})
	}
}

func TestRunHelpUsesSharedRuntimeBeforeQueryValidation(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"--help"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("run(--help) status = %d, want %d", status, runtimecontract.StatusOK)
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	for _, want := range []string{
		"Description:",
		"Search a pre-built SCIP index for symbols, references, implementations, packages, and static graph hints.",
		"Usage:",
		"scip-search symbols --index <index-path> --name <name> [--name <name>]... [--one-line|--nested-json|--json]",
		"scip-search references --index <index-path> [--symbol <scip-symbol>]... [--name <name>]... [--one-line|--json|--location-only]",
		"scip-search implementations --index <index-path> [--symbol <scip-symbol>]... [--name <name>]... [--one-line|--json|--location-only]",
		"scip-search packages --index <index-path> [--prefix <prefix>] [--one-line|--json]",
		"scip-search graph --index <index-path> [--symbol <scip-symbol>]... [--name <name>]... [--one-line|--json|--markdown]",
		"scip-search impact --index <index-path> [--symbol <scip-symbol>]... [--name <name>]... [--one-line|--json|--markdown]",
		"scip-search graph-export --index <index-path> [--symbol <scip-symbol>]... [--name <name>]... [--package-prefix <prefix>]... [-o <path>]",
		"scip-search aggregate-index --project-root <path-or-file-uri>",
		"scip-search reroot --index <input-scip-path> --project-root <abs-path-or-file-uri> --out <output-scip-path>",
		"graph-export     Export the factual SCIP symbol graph as JSON.",
		"aggregate-index  Build one standard SCIP index from one or more same-language input indexes.",
		"reroot           Copy a SCIP index with a different metadata project root.",
		"Output:",
		"--one-line     Grep-style text output; default for all query commands.",
		"--markdown     Multi-line Markdown text for graph and impact commands.",
		"--location-only  Location-only text output for exact-symbol references and implementations.",
		"--nested-json  Compact package-grouped JSON output for symbols only.",
		"One-line formats:",
		"symbols          <path>:<line>:<column> symbol=\"<packageKey> <descriptor>\"; match=<source>; text=<text>",
		"references       <path>:<line>:<column> symbol=\"<referenced-symbol>\"; roles=<roles>",
		"implementations  <path>:<line>:<column> symbol=\"<implementation-symbol>\"",
		"graph            <path>:<line>:<column> symbol=\"<symbol>\"; direction=<incoming|outgoing>; roles=<roles>",
		"impact           <path>:<line>:<column> symbol=\"<symbol>\"; section=<review|dependency|tests>; ...",
		"location-only    <path>:<line>:<column>",
		"symbols accepts repeated --name; references, implementations, graph, callers, callees, impact, and graph-export accept repeated --name and --symbol.",
		"--location-only for references and implementations requires --symbol and cannot be used with --name.",
		"Repeated results are de-duplicated.",
		"references, implementations, graph, callers, callees, and impact require --symbol, --name, or both.",
		"graph, callers, callees, and impact are static SCIP-derived hints, not complete runtime call graphs.",
		"graph-export emits JSON only, accepts optional symbol, name, and package-prefix filters, and can write to a file with -o.",
		"aggregate-index is a pre-query artifact generation step; query commands still read one caller-selected --index.",
		"Reads an existing SCIP index; does not generate, update, or discover indexes.",
		"Exit codes:",
		"2  usage error",
		"4  validation error",
		"Examples:",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("stdout = %q, want substring %q", stdout.String(), want)
		}
	}
	if strings.HasPrefix(strings.TrimSpace(stdout.String()), "{") {
		t.Fatalf("stdout = %q, want non-JSON help output", stdout.String())
	}
}

func TestRunVersionUsesBuildIdentityBeforeQueryValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		identity version.BuildIdentity
		want     []string
	}{
		{
			name: "release",
			identity: version.BuildIdentity{
				Release: "v2.0.0",
			},
			want: []string{"scip-search", "release", "v2.0.0"},
		},
		{
			name: "source",
			identity: version.BuildIdentity{
				SourceRef:      "local",
				SourceRevision: "abc999",
			},
			want: []string{"scip-search", "source", "local", "abc999"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var stdout bytes.Buffer
			var stderr bytes.Buffer

			status := runWithBuildIdentity([]string{"--version"}, &stdout, &stderr, test.identity)

			if status != runtimecontract.StatusOK {
				t.Fatalf("runWithBuildIdentity(--version) status = %d, want %d", status, runtimecontract.StatusOK)
			}
			if stdout.String() == "" {
				t.Fatal("stdout is empty, want version output")
			}
			for _, want := range test.want {
				if !strings.Contains(stdout.String(), want) {
					t.Fatalf("stdout = %q, want substring %q", stdout.String(), want)
				}
			}
			if stderr.String() != "" {
				t.Fatalf("stderr = %q, want empty", stderr.String())
			}
			if strings.HasPrefix(strings.TrimSpace(stdout.String()), "{") {
				t.Fatalf("stdout = %q, want non-JSON version output", stdout.String())
			}
		})
	}
}

func TestRunProductionIndexLoadingFailuresAcrossDocumentedCommands(t *testing.T) {
	t.Parallel()

	failures := []struct {
		name       string
		indexPath  func(t *testing.T) string
		assertPath func(t *testing.T, path string)
	}{
		{
			name: "nonexistent",
			indexPath: func(t *testing.T) string {
				t.Helper()

				return filepath.Join(t.TempDir(), "missing.scip")
			},
			assertPath: func(t *testing.T, path string) {
				t.Helper()

				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("os.Stat(%q) error = %v, want nonexistent selected index", path, err)
				}
			},
		},
		{
			name: "directory",
			indexPath: func(t *testing.T) string {
				t.Helper()

				return t.TempDir()
			},
			assertPath: func(t *testing.T, path string) {
				t.Helper()

				info, err := os.Stat(path)
				if err != nil {
					t.Fatalf("os.Stat(%q) error = %v", path, err)
				}
				if !info.IsDir() {
					t.Fatalf("selected index path %q is not a directory after run", path)
				}
			},
		},
		{
			name: "invalid",
			indexPath: func(t *testing.T) string {
				t.Helper()

				return writeSelectedIndexBytes(t, []byte("not a SCIP protobuf"))
			},
			assertPath: func(t *testing.T, path string) {
				t.Helper()

				assertSelectedIndexBytes(t, path, []byte("not a SCIP protobuf"))
			},
		},
	}

	for _, command := range documentedQueryCommands() {
		for _, failure := range failures {
			t.Run(command+"/"+failure.name, func(t *testing.T) {
				t.Parallel()

				indexPath := failure.indexPath(t)
				var stdout bytes.Buffer
				var stderr bytes.Buffer

				status := run(documentedCommandArgs(command, indexPath), &stdout, &stderr)

				assertIndexLoadFailure(t, status, &stdout, &stderr)
				failure.assertPath(t, indexPath)
			})
		}
	}
}

func TestRunDeterministicUnreadableOpenFailureAcrossDocumentedCommands(t *testing.T) {
	t.Parallel()

	for _, command := range documentedQueryCommands() {
		t.Run(command, func(t *testing.T) {
			t.Parallel()

			indexPath := writeSelectedIndexBytes(t, []byte("kept unreadable by injected loader failure"))
			loader := &openFailureLoader{}
			handlers := newBoundaryHandlers()
			var stdout bytes.Buffer
			var stderr bytes.Buffer

			status := runWithTestRuntime(documentedCommandArgs(command, indexPath), loader, handlers, &stdout, &stderr)

			assertIndexLoadFailure(t, status, &stdout, &stderr)
			if got, want := loader.paths, []string{indexPath}; !slices.Equal(got, want) {
				t.Fatalf("loader paths = %v, want only selected index %q", got, indexPath)
			}
			assertNoBoundaryHandlerCalls(t, handlers)
			assertSelectedIndexBytes(t, indexPath, []byte("kept unreadable by injected loader failure"))
		})
	}
}

func TestRunValidGeneratedSCIPLoadsReachQueryBoundaryAcrossDocumentedCommands(t *testing.T) {
	t.Parallel()

	for _, command := range documentedQueryCommands() {
		t.Run(command, func(t *testing.T) {
			t.Parallel()

			indexPath := writeValidSelectedSCIPIndex(t, command)
			handlers := newBoundaryHandlers()
			selectedHandler := handlers[command].(*boundaryHandler)
			var stdout bytes.Buffer
			var stderr bytes.Buffer

			status := runWithProductionLoader(documentedCommandArgs(command, indexPath), handlers, &stdout, &stderr)

			if status != runtimecontract.StatusOK {
				t.Fatalf("runWithProductionLoader(%s) status = %d, want %d", command, status, runtimecontract.StatusOK)
			}
			if stderr.String() != "" {
				t.Fatalf("stderr = %q, want empty", stderr.String())
			}
			if selectedHandler.calls != 1 {
				t.Fatalf("%s handler calls = %d, want 1", command, selectedHandler.calls)
			}
			loaded, ok := selectedHandler.loaded.(runtimecontract.LoadedIndex)
			if !ok {
				t.Fatalf("%s handler loaded context = %T, want runtime LoadedIndex", command, selectedHandler.loaded)
			}
			if loaded.Path != indexPath {
				t.Fatalf("%s loaded path = %q, want selected index %q", command, loaded.Path, indexPath)
			}
			if got := loaded.Index.GetMetadata().GetToolInfo().GetName(); got != command {
				t.Fatalf("%s loaded SCIP tool name = %q, want %q", command, got, command)
			}
			if got, want := selectedHandler.args, documentedQueryArgs(command); !slices.Equal(got, want) {
				t.Fatalf("%s handler args = %v, want %v", command, got, want)
			}
			assertOtherBoundaryHandlersNotCalled(t, handlers, command)
			assertSingleJSONCommand(t, stdout.Bytes(), command)
		})
	}
}

func TestRunProductionSymbolsCommandDefaultsToOneLineOutput(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"symbols", "--index", fixture.IndexPath, "--name", "Supervisor"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("symbols status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	want := strings.Join([]string{
		"supervisor/run.go:15:6 symbol=\"scip-go gomod github.com/liza-mas/liza . agent/SupervisorAgent#\"; match=displayName; text=SupervisorAgent",
		"supervisor/supervisor.go:11:6 symbol=\"scip-go gomod github.com/liza-mas/liza . supervisor/Supervisor#\"; match=displayName; text=Supervisor",
		"supervisor/supervisor.go:19:6 symbol=\"scip-go gomod github.com/liza-mas/liza . supervisor/SupervisorConfig#\"; match=descriptor; text=supervisor/SupervisorConfig#",
		"",
	}, "\n")
	if got := withoutProjectRootHeader(stdout.String()); got != want {
		t.Fatalf("symbols stdout = %q, want one-line output %q", got, want)
	}
}

func TestRunProductionSymbolsCommandAcceptsExplicitOneLineOutput(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"symbols", "--index", fixture.IndexPath, "--name", "Run", "--one-line"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("symbols --one-line status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	if want := "supervisor/run.go:7:6 symbol=\"scip-go gomod github.com/liza-mas/liza . supervisor/Run().\"; match=displayName; text=Run\n"; withoutProjectRootHeader(stdout.String()) != want {
		t.Fatalf("symbols --one-line stdout = %q, want %q", withoutProjectRootHeader(stdout.String()), want)
	}
}

func TestRunProductionSymbolsCommandAcceptsNestedJSONOutput(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"symbols", "--index", fixture.IndexPath, "--name", "Supervisor", "--nested-json"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("symbols --nested-json status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	assertProductionJSONMatchesGolden(t, stdout.Bytes(), "symbols-supervisor.json", fixture.View.Metadata().ProjectRoot)
}

func TestRunProductionSymbolsCommandAcceptsJSONOutput(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"symbols", "--index", fixture.IndexPath, "--name", "Supervisor", "--json"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("symbols --json status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("symbols --json stdout JSON decode failed: %v; output = %q", err, stdout.String())
	}
	if _, ok := payload["symbols"].([]any); !ok {
		t.Fatalf("symbols --json payload = %#v, want top-level symbols array", payload)
	}
	if _, ok := payload["packages"]; ok {
		t.Fatalf("symbols --json payload = %#v, want no top-level packages field", payload)
	}
}

func TestRunProductionSymbolsCommandAcceptsRepeatedNamesInAllOutputModes(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	tests := []struct {
		name      string
		extraArgs []string
	}{
		{name: "one-line"},
		{name: "nested json", extraArgs: []string{"--nested-json"}},
		{name: "json", extraArgs: []string{"--json"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var stdout bytes.Buffer
			var stderr bytes.Buffer
			args := []string{
				"symbols",
				"--index",
				fixture.IndexPath,
				"--name",
				"Beta",
				"--name",
				"Alpha",
				"--name",
				"Alpha",
			}
			args = append(args, test.extraArgs...)

			status := run(args, &stdout, &stderr)

			if status != runtimecontract.StatusOK {
				t.Fatalf("symbols repeated --name status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
			}
			if stderr.String() != "" {
				t.Fatalf("stderr = %q, want empty", stderr.String())
			}
			if test.name == "json" {
				payload := decodeJSONValue(t, stdout.Bytes()).(map[string]any)
				assertSymbolResultArrayField(t, payload, "symbols", []string{
					traversaltest.AlphaSymbol,
					traversaltest.BetaSymbol,
				})
				return
			}
			if test.name == "nested json" {
				output := stdout.String()
				for _, want := range []string{"cmd/Alpha().", "pkg/Beta#"} {
					if !strings.Contains(output, want) {
						t.Fatalf("symbols repeated --name nested JSON output = %q, want descriptor %q", output, want)
					}
				}
				return
			}
			for _, want := range []string{traversaltest.AlphaSymbol, traversaltest.BetaSymbol} {
				if got := strings.Count(stdout.String(), want); got != 1 {
					t.Fatalf("symbols repeated --name one-line count for %q = %d, want 1; output = %q", want, got, stdout.String())
				}
			}
		})
	}
}

func TestRunProductionPackagesCommandUsesDiscoveryImplementation(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"packages", "--index", fixture.IndexPath}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("packages status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	want := strings.Join([]string{
		"github.com/liza-mas/scip-search gomod example.com/scheme-only .",
		"scip-go github.com/liza-mas/scip-search example.com/manager-only .",
		"scip-go gomod example.com/dependency v1.2.3",
		"scip-go gomod example.com/descriptor-only .",
		"scip-go gomod example.com/fixture .",
		"scip-go gomod example.com/path-only .",
		"scip-go gomod example.com/symbol-name-only .",
		"scip-go gomod example.com/version-only github.com/liza-mas/scip-search",
		"scip-go gomod github.com/liza-mas/liza .",
		"scip-go gomod github.com/liza-mas/scip-search .",
		"scip-go gomod github.com/sourcegraph/scip-bindings .",
		"",
	}, "\n")
	if stdout.String() != want {
		t.Fatalf("packages stdout = %q, want one-line output %q", stdout.String(), want)
	}
}

func TestRunProductionPackagesCommandAcceptsPrefix(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"packages", "--index", fixture.IndexPath, "--prefix", "github.com/liza-mas/"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("packages prefix status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	want := strings.Join([]string{
		"scip-go gomod github.com/liza-mas/liza .",
		"scip-go gomod github.com/liza-mas/scip-search .",
		"",
	}, "\n")
	if stdout.String() != want {
		t.Fatalf("packages prefix stdout = %q, want one-line output %q", stdout.String(), want)
	}
}

func TestRunProductionPackagesCommandAcceptsJSONOutput(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"packages", "--index", fixture.IndexPath, "--json"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("packages --json status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	assertProductionJSONMatchesGolden(t, stdout.Bytes(), "packages-all.json", "")
}

func TestRunProductionImplementationsCommandDefaultsToOneLineOutput(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"implementations", "--index", fixture.IndexPath, "--symbol", traversaltest.ImplSymbol}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("implementations status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	want := "cmd/alpha.go:3:7 symbol=\"scip-go gomod example.com/fixture . cmd/Alpha().\"\n"
	if got := withoutProjectRootHeader(stdout.String()); got != want {
		t.Fatalf("implementations stdout = %q, want one-line output %q", got, want)
	}
}

func TestRunProductionImplementationsCommandAcceptsJSONOutput(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"implementations", "--index", fixture.IndexPath, "--symbol", traversaltest.ImplSymbol, "--json"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("implementations --json status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	assertProductionImplementationsJSONMatchesGolden(t, stdout.Bytes(), "implementations-impl.json", fixture.View.Metadata().ProjectRoot)
}

func TestRunProductionImplementationsCommandAcceptsLocationOnlyOutput(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{
		"implementations",
		"--index",
		fixture.IndexPath,
		"--symbol",
		traversaltest.ImplSymbol,
		"--symbol",
		traversaltest.AlphaSymbol,
		"--location-only",
	}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("implementations --location-only status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	want := "cmd/alpha.go:3:7\n"
	if stdout.String() != want {
		t.Fatalf("implementations --location-only stdout = %q, want %q", stdout.String(), want)
	}
}

func TestRunProductionImplementationsCommandAcceptsNameResolution(t *testing.T) {
	t.Parallel()

	indexPath := writeImplementationNameFixtureIndex(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"implementations", "--index", indexPath, "--name", "Runnable"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("implementations --name status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	want := "impl/concrete.go:4:3 symbol=\"scip-go gomod example.com/name . impl/ConcreteDoer#\"\n"
	if got := withoutProjectRootHeader(stdout.String()); got != want {
		t.Fatalf("implementations --name stdout = %q, want one-line output %q", got, want)
	}
}

func TestRunProductionImplementationsCommandCombinesSymbolAndNameInJSON(t *testing.T) {
	t.Parallel()

	indexPath := writeImplementationNameFixtureIndex(t)
	const (
		absentSymbol = "scip-go gomod example.com/name . api/Absent#"
		targetSymbol = "scip-go gomod example.com/name . api/Runnable#"
	)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{
		"implementations",
		"--index",
		indexPath,
		"--symbol",
		targetSymbol,
		"--symbol",
		absentSymbol,
		"--name",
		"Runnable",
		"--name",
		"Runnable",
		"--json",
	}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("implementations --symbol --name --json status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	payload := decodeJSONValue(t, stdout.Bytes()).(map[string]any)
	assertStringArrayField(t, payload, "symbols", []string{
		absentSymbol,
		targetSymbol,
	})
	queries := payload["queries"].([]any)
	if len(queries) != 2 {
		t.Fatalf("queries = %#v, want two per-symbol implementation queries", queries)
	}
	assertQuerySymbol(t, queries[0], absentSymbol)
	assertQuerySymbol(t, queries[1], targetSymbol)
}

func TestRunProductionImplementationsCommandDeduplicatesRepeatedExactSymbols(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{
		"implementations",
		"--index",
		fixture.IndexPath,
		"--symbol",
		traversaltest.ImplSymbol,
		"--symbol",
		traversaltest.ImplSymbol,
		"--json",
	}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("implementations duplicate --symbol --json status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	payload := decodeJSONValue(t, stdout.Bytes()).(map[string]any)
	assertQuerySymbol(t, payload, traversaltest.ImplSymbol)
	if _, ok := payload["queries"]; ok {
		t.Fatalf("payload = %#v, want legacy single-symbol payload after duplicate exact symbol de-dupe", payload)
	}
}

func TestRunProductionImplementationsCommandAcceptsMultipleExactSymbolsInJSON(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{
		"implementations",
		"--index",
		fixture.IndexPath,
		"--symbol",
		traversaltest.ImplSymbol,
		"--symbol",
		traversaltest.AlphaSymbol,
		"--json",
	}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("implementations repeated --symbol --json status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	payload := decodeJSONValue(t, stdout.Bytes()).(map[string]any)
	assertStringArrayField(t, payload, "symbols", []string{traversaltest.AlphaSymbol, traversaltest.ImplSymbol})
	queries := payload["queries"].([]any)
	if len(queries) != 2 {
		t.Fatalf("queries = %#v, want two per-symbol implementation queries", queries)
	}
	assertQuerySymbol(t, queries[0], traversaltest.AlphaSymbol)
	assertQuerySymbol(t, queries[1], traversaltest.ImplSymbol)
}

func TestRunProductionReferencesCommandDefaultsToOneLineOutput(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"references", "--index", fixture.IndexPath, "--symbol", traversaltest.AlphaSymbol}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("references status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	want := strings.Join([]string{
		"cmd/alpha.go:9:2 symbol=\"scip-go gomod example.com/fixture . cmd/Alpha().\"; roles=8",
		"pkg/beta.go:13:5 symbol=\"scip-go gomod example.com/fixture . pkg/Beta#\"; roles=8",
		"",
	}, "\n")
	if got := withoutProjectRootHeader(stdout.String()); got != want {
		t.Fatalf("references stdout = %q, want one-line output %q", got, want)
	}
}

func TestRunProductionReferencesCommandAcceptsJSONOutput(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"references", "--index", fixture.IndexPath, "--symbol", traversaltest.BetaSymbol, "--json"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("references --json status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	assertProductionJSONMatchesReferenceGolden(t, stdout.Bytes(), "references-beta.json", fixture.View.Metadata().ProjectRoot)
}

func TestRunProductionReferencesCommandAcceptsLocationOnlyOutput(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{
		"references",
		"--index",
		fixture.IndexPath,
		"--symbol",
		traversaltest.BetaSymbol,
		"--symbol",
		traversaltest.AlphaSymbol,
		"--location-only",
	}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("references --location-only status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	want := strings.Join([]string{
		"cmd/alpha.go:9:2",
		"pkg/beta.go:13:5",
		"",
	}, "\n")
	if stdout.String() != want {
		t.Fatalf("references --location-only stdout = %q, want %q", stdout.String(), want)
	}
}

func TestRunProductionReferencesCommandAcceptsNameResolution(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"references", "--index", fixture.IndexPath, "--name", "Alpha"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("references --name status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	want := strings.Join([]string{
		"cmd/alpha.go:9:2 symbol=\"scip-go gomod example.com/fixture . cmd/Alpha().\"; roles=8",
		"pkg/beta.go:13:5 symbol=\"scip-go gomod example.com/fixture . pkg/Beta#\"; roles=8",
		"",
	}, "\n")
	if got := withoutProjectRootHeader(stdout.String()); got != want {
		t.Fatalf("references --name stdout = %q, want one-line output %q", got, want)
	}
}

func TestRunProductionReferencesCommandNameResolutionDeduplicatesRelatedSymbols(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"references", "--index", fixture.IndexPath, "--name", "a"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("references --name status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	want := strings.Join([]string{
		"cmd/alpha.go:9:2 symbol=\"scip-go gomod example.com/fixture . cmd/Alpha().\"; roles=8",
		"pkg/beta.go:13:5 symbol=\"scip-go gomod example.com/fixture . pkg/Beta#\"; roles=8",
		"",
	}, "\n")
	if got := withoutProjectRootHeader(stdout.String()); got != want {
		t.Fatalf("references --name overlapping symbols stdout = %q, want deduplicated output %q", got, want)
	}
}

func TestRunProductionReferencesCommandCombinesSymbolAndNameInJSON(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{
		"references",
		"--index",
		fixture.IndexPath,
		"--symbol",
		traversaltest.BetaSymbol,
		"--symbol",
		traversaltest.AlphaSymbol,
		"--name",
		"Alpha",
		"--name",
		"Alpha",
		"--json",
	}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("references --symbol --name --json status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	payload := decodeJSONValue(t, stdout.Bytes()).(map[string]any)
	assertStringArrayField(t, payload, "symbols", []string{traversaltest.AlphaSymbol, traversaltest.BetaSymbol})
	queries := payload["queries"].([]any)
	if len(queries) != 2 {
		t.Fatalf("queries = %#v, want two per-symbol reference queries", queries)
	}
	assertQuerySymbol(t, queries[0], traversaltest.AlphaSymbol)
	assertQuerySymbol(t, queries[1], traversaltest.BetaSymbol)
}

func TestRunProductionReferencesCommandDeduplicatesRepeatedExactSymbols(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{
		"references",
		"--index",
		fixture.IndexPath,
		"--symbol",
		traversaltest.AlphaSymbol,
		"--symbol",
		traversaltest.AlphaSymbol,
		"--json",
	}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("references duplicate --symbol --json status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	payload := decodeJSONValue(t, stdout.Bytes()).(map[string]any)
	assertQuerySymbol(t, payload, traversaltest.AlphaSymbol)
	if _, ok := payload["queries"]; ok {
		t.Fatalf("payload = %#v, want legacy single-symbol payload after duplicate exact symbol de-dupe", payload)
	}
}

func TestRunProductionReferencesCommandAcceptsMultipleExactSymbolsInJSON(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{
		"references",
		"--index",
		fixture.IndexPath,
		"--symbol",
		traversaltest.BetaSymbol,
		"--symbol",
		traversaltest.AlphaSymbol,
		"--json",
	}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("references repeated --symbol --json status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	payload := decodeJSONValue(t, stdout.Bytes()).(map[string]any)
	assertStringArrayField(t, payload, "symbols", []string{traversaltest.AlphaSymbol, traversaltest.BetaSymbol})
	queries := payload["queries"].([]any)
	if len(queries) != 2 {
		t.Fatalf("queries = %#v, want two per-symbol reference queries", queries)
	}
	assertQuerySymbol(t, queries[0], traversaltest.AlphaSymbol)
	assertQuerySymbol(t, queries[1], traversaltest.BetaSymbol)
}

func TestRunProductionGraphCommandDefaultsToOneLineOutput(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"graph", "--index", fixture.IndexPath, "--symbol", traversaltest.AlphaSymbol}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("graph status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	for _, want := range []string{
		"cmd/alpha.go:3:7 symbol=\"scip-go gomod example.com/fixture . cmd/Alpha().\"; kind=definition",
		"direction=incoming",
		"relationship=",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("graph stdout = %q, want substring %q", stdout.String(), want)
		}
	}
	if strings.Contains(stdout.String(), "[SCIP Static Graph]") {
		t.Fatalf("graph stdout = %q, want one-line default output", stdout.String())
	}
}

func TestRunProductionGraphCommandAcceptsMarkdownOutput(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"graph", "--index", fixture.IndexPath, "--symbol", traversaltest.AlphaSymbol, "--markdown"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("graph --markdown status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	for _, want := range []string{"[SCIP Static Graph]", "Incoming:", "Outgoing:", "Relationships:"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("graph --markdown stdout = %q, want substring %q", stdout.String(), want)
		}
	}
}

func TestRunProductionImpactCommandAcceptsJSONOutput(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"impact", "--index", fixture.IndexPath, "--name", "Alpha", "--json"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("impact --json status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	payload := decodeJSONValue(t, stdout.Bytes()).(map[string]any)
	assertStringArrayField(t, payload, "symbols", []string{traversaltest.AlphaSymbol})
	queries := payload["queries"].([]any)
	if len(queries) != 1 {
		t.Fatalf("queries = %#v, want one impact query", queries)
	}
	query := queries[0].(map[string]any)
	for _, field := range []string{"review", "dependencies", "relationships", "tests"} {
		if _, ok := query[field].([]any); !ok {
			t.Fatalf("impact query field %s = %#v, want array", field, query[field])
		}
	}
}

func TestRunProductionGraphExportCommandEmitsJSONArtifact(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"graph-export", "--index", fixture.IndexPath, "--package-prefix", "example.com/fixture"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("graph-export status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	payload := decodeJSONValue(t, stdout.Bytes()).(map[string]any)
	if payload["schema_version"] != "scip.graph-export.v1" {
		t.Fatalf("schema_version = %#v, want graph export v1", payload["schema_version"])
	}
	generator := payload["generator"].(map[string]any)
	if generator["name"] != "scip-search" {
		t.Fatalf("generator = %#v, want scip-search", generator)
	}
	inputs := payload["inputs"].(map[string]any)
	scipIndex := inputs["scip_index"].(map[string]any)
	if scipIndex["path"] != fixture.IndexPath {
		t.Fatalf("input path = %#v, want selected fixture path %q", scipIndex["path"], fixture.IndexPath)
	}
	if fingerprint, ok := scipIndex["fingerprint"].(string); !ok || !strings.HasPrefix(fingerprint, "sha256:") {
		t.Fatalf("fingerprint = %#v, want sha256 fingerprint", scipIndex["fingerprint"])
	}
	if scipIndex["project_root"] != fixture.View.Metadata().ProjectRoot {
		t.Fatalf("project_root = %#v, want selected index project root %q", scipIndex["project_root"], fixture.View.Metadata().ProjectRoot)
	}
	nodes := payload["nodes"].([]any)
	edges := payload["edges"].([]any)
	if len(nodes) == 0 {
		t.Fatal("nodes is empty, want exported symbols")
	}
	assertExportNodeClosure(t, nodes, edges)
}

func TestRunAggregateIndexWritesValidAggregateSCIP(t *testing.T) {
	t.Parallel()

	repoRoot := filepath.Join(t.TempDir(), "repo")
	first := writeAggregateInputIndex(t, repoRoot, "apps/web/src", "App.tsx", "scip-typescript npm example 1.0.0 web/App#")
	second := writeAggregateInputIndex(t, repoRoot, "services/api", "../api.ts", "scip-typescript npm example 1.0.0 api/API#")
	outPath := filepath.Join(t.TempDir(), "typescript.scip")
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{
		"aggregate-index",
		"--project-root",
		repoRoot + string(os.PathSeparator),
		"--root",
		"apps/web/src",
		"--index",
		first,
		"--root",
		"services/api",
		"--index",
		second,
		"--out",
		outPath,
	}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("aggregate-index status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stdout.String() != "" || stderr.String() != "" {
		t.Fatalf("stdout = %q stderr = %q, want both empty", stdout.String(), stderr.String())
	}
	aggregateIndex := readSCIPIndex(t, outPath)
	if aggregateIndex.GetMetadata().GetProjectRoot() != "file://"+filepath.ToSlash(repoRoot) {
		t.Fatalf("aggregate project_root = %q, want repo root", aggregateIndex.GetMetadata().GetProjectRoot())
	}
	if got, want := aggregateDocumentPaths(aggregateIndex), []string{"apps/web/src/App.tsx", "services/api.ts"}; !slices.Equal(got, want) {
		t.Fatalf("aggregate document paths = %v, want %v", got, want)
	}
}

func TestRunAggregateIndexRewritesSingleInputSCIP(t *testing.T) {
	t.Parallel()

	repoRoot := filepath.Join(t.TempDir(), "repo")
	input := writeAggregateInputIndex(t, repoRoot, "apps/web/src", "../vite.config.ts", "scip-typescript npm example 1.0.0 web/Config#")
	outPath := filepath.Join(t.TempDir(), "typescript.scip")
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{
		"aggregate-index",
		"--project-root",
		repoRoot,
		"--root",
		"apps/web/src",
		"--index",
		input,
		"--out",
		outPath,
	}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("aggregate-index status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stdout.String() != "" || stderr.String() != "" {
		t.Fatalf("stdout = %q stderr = %q, want both empty", stdout.String(), stderr.String())
	}
	aggregateIndex := readSCIPIndex(t, outPath)
	if aggregateIndex.GetMetadata().GetProjectRoot() != "file://"+filepath.ToSlash(repoRoot) {
		t.Fatalf("aggregate project_root = %q, want repo root", aggregateIndex.GetMetadata().GetProjectRoot())
	}
	if got, want := aggregateDocumentPaths(aggregateIndex), []string{"apps/web/vite.config.ts"}; !slices.Equal(got, want) {
		t.Fatalf("aggregate document paths = %v, want %v", got, want)
	}
}

func TestRunAggregateIndexStatusMapping(t *testing.T) {
	t.Parallel()

	repoRoot := filepath.Join(t.TempDir(), "repo")
	valid := writeAggregateInputIndex(t, repoRoot, "apps/a", "main.ts", "scip-typescript npm example 1.0.0 a/Main#")
	duplicate := writeAggregateInputIndex(t, repoRoot, "apps/b", "main.ts", "scip-typescript npm example 1.0.0 b/Main#")
	tests := []struct {
		name   string
		args   []string
		status runtimecontract.Status
	}{
		{
			name:   "malformed pairs are usage",
			args:   []string{"aggregate-index", "--project-root", repoRoot, "--root", "apps/a", "--out", filepath.Join(t.TempDir(), "out.scip")},
			status: runtimecontract.StatusUsage,
		},
		{
			name:   "missing pairs are usage",
			args:   []string{"aggregate-index", "--project-root", repoRoot, "--out", filepath.Join(t.TempDir(), "out.scip")},
			status: runtimecontract.StatusUsage,
		},
		{
			name: "invalid input is index load",
			args: []string{
				"aggregate-index", "--project-root", repoRoot,
				"--root", "apps/a", "--index", writeSelectedIndexBytes(t, []byte("not scip")),
				"--root", "apps/b", "--index", valid,
				"--out", filepath.Join(t.TempDir(), "out.scip"),
			},
			status: runtimecontract.StatusIndexLoad,
		},
		{
			name: "aggregate validation is status 4",
			args: []string{
				"aggregate-index", "--project-root", repoRoot,
				"--root", ".", "--index", valid,
				"--root", ".", "--index", duplicate,
				"--out", filepath.Join(t.TempDir(), "out.scip"),
			},
			status: runtimecontract.StatusValidation,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var stdout bytes.Buffer
			var stderr bytes.Buffer

			status := run(test.args, &stdout, &stderr)

			if status != test.status {
				t.Fatalf("run(%v) status = %d, want %d; stderr = %q", test.args, status, test.status, stderr.String())
			}
			if stdout.String() != "" {
				t.Fatalf("stdout = %q, want empty", stdout.String())
			}
			if stderr.String() == "" {
				t.Fatal("stderr is empty, want diagnostic")
			}
		})
	}
}

func TestRunRerootWritesIndexResolvedAgainstNewRoot(t *testing.T) {
	t.Parallel()

	// GIVEN a repo-root index and a worktree root
	repoRoot := filepath.Join(t.TempDir(), "repo")
	input := writeAggregateInputIndex(t, repoRoot, ".", "src/App.tsx", "scip-typescript npm example 1.0.0 web/App#")
	worktree := filepath.Join(t.TempDir(), "worktree")
	outPath := filepath.Join(t.TempDir(), "rerooted.scip")
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	// WHEN
	status := run([]string{"reroot", "--index", input, "--project-root", worktree, "--out", outPath}, &stdout, &stderr)

	// THEN queries print the worktree root and otherwise match the input
	if status != runtimecontract.StatusOK {
		t.Fatalf("reroot status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stdout.String() != "" || stderr.String() != "" {
		t.Fatalf("stdout = %q stderr = %q, want both empty", stdout.String(), stderr.String())
	}
	inputHeader, inputLines := symbolsOneLine(t, input, "App")
	outputHeader, outputLines := symbolsOneLine(t, outPath, "App")
	if inputHeader != "# project_root=file://"+filepath.ToSlash(repoRoot) {
		t.Fatalf("input header = %q, want repo root", inputHeader)
	}
	if outputHeader != "# project_root=file://"+filepath.ToSlash(worktree) {
		t.Fatalf("rerooted header = %q, want worktree root", outputHeader)
	}
	if len(inputLines) == 0 || !slices.Equal(outputLines, inputLines) {
		t.Fatalf("rerooted results = %q, want non-empty input results %q", outputLines, inputLines)
	}
}

func TestRunRerootStatusMapping(t *testing.T) {
	t.Parallel()

	repoRoot := filepath.Join(t.TempDir(), "repo")
	valid := writeAggregateInputIndex(t, repoRoot, ".", "main.ts", "scip-typescript npm example 1.0.0 a/Main#")
	worktree := filepath.Join(t.TempDir(), "worktree")
	tests := []struct {
		name   string
		args   []string
		status runtimecontract.Status
	}{
		{
			name:   "missing project root is usage",
			args:   []string{"reroot", "--index", valid, "--out", filepath.Join(t.TempDir(), "out.scip")},
			status: runtimecontract.StatusUsage,
		},
		{
			name:   "relative project root is usage",
			args:   []string{"reroot", "--index", valid, "--project-root", "worktree", "--out", filepath.Join(t.TempDir(), "out.scip")},
			status: runtimecontract.StatusUsage,
		},
		{
			name:   "invalid input is index load",
			args:   []string{"reroot", "--index", writeSelectedIndexBytes(t, []byte("not scip")), "--project-root", worktree, "--out", filepath.Join(t.TempDir(), "out.scip")},
			status: runtimecontract.StatusIndexLoad,
		},
		{
			name:   "missing input is index load",
			args:   []string{"reroot", "--index", filepath.Join(t.TempDir(), "absent.scip"), "--project-root", worktree, "--out", filepath.Join(t.TempDir(), "out.scip")},
			status: runtimecontract.StatusIndexLoad,
		},
		{
			name:   "output equal to input is validation",
			args:   []string{"reroot", "--index", valid, "--project-root", worktree, "--out", valid},
			status: runtimecontract.StatusValidation,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var stdout bytes.Buffer
			var stderr bytes.Buffer

			status := run(test.args, &stdout, &stderr)

			if status != test.status {
				t.Fatalf("run(%v) status = %d, want %d; stderr = %q", test.args, status, test.status, stderr.String())
			}
			if stdout.String() != "" {
				t.Fatalf("stdout = %q, want empty", stdout.String())
			}
			if stderr.String() == "" {
				t.Fatal("stderr is empty, want diagnostic")
			}
		})
	}
}

func TestRunRerootRejectsOutputAliasedThroughSymlinkedDirectory(t *testing.T) {
	t.Parallel()

	// GIVEN --out names the input file through a symlinked directory
	input := writeAggregateInputIndex(t, filepath.Join(t.TempDir(), "repo"), ".", "main.ts", "scip-typescript npm example 1.0.0 a/Main#")
	original, err := os.ReadFile(input)
	if err != nil {
		t.Fatalf("os.ReadFile(%q) error = %v", input, err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(filepath.Dir(input), alias); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	// WHEN
	status := run([]string{
		"reroot", "--index", input, "--project-root", filepath.Join(t.TempDir(), "worktree"),
		"--out", filepath.Join(alias, filepath.Base(input)),
	}, &stdout, &stderr)

	// THEN
	if status != runtimecontract.StatusValidation {
		t.Fatalf("reroot status = %d, want %d; stderr = %q", status, runtimecontract.StatusValidation, stderr.String())
	}
	assertSelectedIndexBytes(t, input, original)
}

func symbolsOneLine(t *testing.T, indexPath string, name string) (string, []string) {
	t.Helper()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if status := run([]string{"symbols", "--index", indexPath, "--name", name, "--one-line"}, &stdout, &stderr); status != runtimecontract.StatusOK {
		t.Fatalf("symbols status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	lines := strings.Split(strings.TrimRight(stdout.String(), "\n"), "\n")
	return lines[0], lines[1:]
}

func TestRunProjectRootMetadataForPathBearingOutputs(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	header := "# project_root=" + fixture.View.Metadata().ProjectRoot + "\n"
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"symbols", "--index", fixture.IndexPath, "--name", "Run", "--one-line"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("symbols --one-line status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), header) {
		t.Fatalf("symbols --one-line stdout = %q, want project-root header %q", stdout.String(), header)
	}

	stdout.Reset()
	stderr.Reset()
	status = run([]string{"symbols", "--index", fixture.IndexPath, "--name", "Run", "--nested-json"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("symbols --nested-json status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	payload := decodeJSONValue(t, stdout.Bytes()).(map[string]any)
	assertProjectRootField(t, payload, fixture.View.Metadata().ProjectRoot)

	for _, test := range []struct {
		name string
		args []string
	}{
		{
			name: "symbols json",
			args: []string{"symbols", "--index", fixture.IndexPath, "--name", "Run", "--json"},
		},
		{
			name: "references json",
			args: []string{"references", "--index", fixture.IndexPath, "--symbol", traversaltest.AlphaSymbol, "--json"},
		},
		{
			name: "implementations json",
			args: []string{"implementations", "--index", fixture.IndexPath, "--symbol", traversaltest.ImplSymbol, "--json"},
		},
		{
			name: "graph json",
			args: []string{"graph", "--index", fixture.IndexPath, "--symbol", traversaltest.AlphaSymbol, "--json"},
		},
		{
			name: "callers json",
			args: []string{"callers", "--index", fixture.IndexPath, "--symbol", traversaltest.BetaSymbol, "--json"},
		},
		{
			name: "callees json",
			args: []string{"callees", "--index", fixture.IndexPath, "--symbol", traversaltest.AlphaSymbol, "--json"},
		},
		{
			name: "impact json",
			args: []string{"impact", "--index", fixture.IndexPath, "--symbol", traversaltest.AlphaSymbol, "--json"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stdout bytes.Buffer
			var stderr bytes.Buffer

			status := run(test.args, &stdout, &stderr)

			if status != runtimecontract.StatusOK {
				t.Fatalf("%s status = %d, want %d; stderr = %q", test.name, status, runtimecontract.StatusOK, stderr.String())
			}
			payload := decodeJSONValue(t, stdout.Bytes()).(map[string]any)
			assertProjectRootField(t, payload, fixture.View.Metadata().ProjectRoot)
		})
	}

	stdout.Reset()
	stderr.Reset()
	status = run([]string{"references", "--index", fixture.IndexPath, "--symbol", traversaltest.AlphaSymbol, "--location-only"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("references --location-only status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if strings.Contains(stdout.String(), "project_root") {
		t.Fatalf("references --location-only stdout = %q, want no project-root header", stdout.String())
	}
}

func TestRunProductionGraphExportCommandWritesJSONArtifactToOutputFile(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	outputPath := filepath.Join(t.TempDir(), "graph-export.json")
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{
		"graph-export",
		"--index",
		fixture.IndexPath,
		"--package-prefix",
		"example.com/fixture",
		"-o",
		outputPath,
	}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("graph-export -o status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stdout.String() != "" {
		t.Fatalf("stdout = %q, want empty when graph-export writes to -o path", stdout.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	content, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("os.ReadFile(%q) error = %v", outputPath, err)
	}
	payload := decodeJSONValue(t, content).(map[string]any)
	if payload["schema_version"] != "scip.graph-export.v1" {
		t.Fatalf("schema_version = %#v, want graph export v1", payload["schema_version"])
	}
	nodes := payload["nodes"].([]any)
	edges := payload["edges"].([]any)
	if len(nodes) == 0 {
		t.Fatal("nodes is empty, want exported symbols")
	}
	assertExportNodeClosure(t, nodes, edges)
}

func TestRunProductionImplementationsEmptyResultPreservesQueriedSymbol(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"implementations", "--index", fixture.IndexPath, "--symbol", traversaltest.AlphaSymbol, "--json"}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("implementations empty --json status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	assertProductionImplementationsJSONMatchesGolden(t, stdout.Bytes(), "implementations-alpha.json", fixture.View.Metadata().ProjectRoot)
}

func TestRunProductionReferencesCommandReturnsEmptyResultsForAbsentExactSymbol(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{
		"references",
		"--index",
		fixture.IndexPath,
		"--symbol",
		"scip-go gomod example.com/fixture . missing/Absent#",
		"--json",
	}, &stdout, &stderr)

	if status != runtimecontract.StatusOK {
		t.Fatalf("references absent --json status = %d, want %d; stderr = %q", status, runtimecontract.StatusOK, stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	assertProductionJSONMatchesReferenceGolden(t, stdout.Bytes(), "references-absent.json", fixture.View.Metadata().ProjectRoot)
}

func TestRunProductionQuerySpecificArgumentUsageFailures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		command string
		args    []string
	}{
		{
			name:    "symbols missing name",
			command: "symbols",
			args:    nil,
		},
		{
			name:    "symbols missing name value",
			command: "symbols",
			args:    []string{"--name"},
		},
		{
			name:    "symbols empty name",
			command: "symbols",
			args:    []string{"--name", ""},
		},
		{
			name:    "symbols flag-shaped name",
			command: "symbols",
			args:    []string{"--name", "--unknown"},
		},
		{
			name:    "symbols duplicate one-line",
			command: "symbols",
			args:    []string{"--name", "Supervisor", "--one-line", "--one-line"},
		},
		{
			name:    "symbols output flags conflict",
			command: "symbols",
			args:    []string{"--name", "Supervisor", "--one-line", "--json"},
		},
		{
			name:    "symbols flat renamed",
			command: "symbols",
			args:    []string{"--name", "Supervisor", "--flat"},
		},
		{
			name:    "symbols unknown trailing flag",
			command: "symbols",
			args:    []string{"--name", "Supervisor", "--unknown"},
		},
		{
			name:    "symbols stray positional before name",
			command: "symbols",
			args:    []string{"stray", "--name", "Supervisor"},
		},
		{
			name:    "symbols stray positional after name",
			command: "symbols",
			args:    []string{"--name", "Supervisor", "stray"},
		},
		{
			name:    "symbols wrong query flag",
			command: "symbols",
			args:    []string{"--symbol", traversaltest.AlphaSymbol},
		},
		{
			name:    "references missing symbol",
			command: "references",
			args:    nil,
		},
		{
			name:    "references missing symbol value",
			command: "references",
			args:    []string{"--symbol"},
		},
		{
			name:    "references empty symbol",
			command: "references",
			args:    []string{"--symbol", ""},
		},
		{
			name:    "references flag-shaped symbol",
			command: "references",
			args:    []string{"--symbol", "--unknown"},
		},
		{
			name:    "references unknown trailing flag",
			command: "references",
			args:    []string{"--symbol", traversaltest.AlphaSymbol, "--unknown"},
		},
		{
			name:    "references duplicate location-only",
			command: "references",
			args:    []string{"--symbol", traversaltest.AlphaSymbol, "--location-only", "--location-only"},
		},
		{
			name:    "references location-only conflicts with json",
			command: "references",
			args:    []string{"--symbol", traversaltest.AlphaSymbol, "--location-only", "--json"},
		},
		{
			name:    "references location-only rejects name",
			command: "references",
			args:    []string{"--name", "Alpha", "--location-only"},
		},
		{
			name:    "references stray positional before symbol",
			command: "references",
			args:    []string{"stray", "--symbol", traversaltest.AlphaSymbol},
		},
		{
			name:    "references stray positional after symbol",
			command: "references",
			args:    []string{"--symbol", traversaltest.AlphaSymbol, "stray"},
		},
		{
			name:    "references wrong query flag",
			command: "references",
			args:    []string{"--prefix", "github.com/liza-mas/"},
		},
		{
			name:    "implementations missing symbol",
			command: "implementations",
			args:    nil,
		},
		{
			name:    "implementations missing symbol value",
			command: "implementations",
			args:    []string{"--symbol"},
		},
		{
			name:    "implementations empty symbol",
			command: "implementations",
			args:    []string{"--symbol", ""},
		},
		{
			name:    "implementations flag-shaped symbol",
			command: "implementations",
			args:    []string{"--symbol", "--unknown"},
		},
		{
			name:    "implementations unknown trailing flag",
			command: "implementations",
			args:    []string{"--symbol", traversaltest.ImplSymbol, "--unknown"},
		},
		{
			name:    "implementations duplicate location-only",
			command: "implementations",
			args:    []string{"--symbol", traversaltest.ImplSymbol, "--location-only", "--location-only"},
		},
		{
			name:    "implementations location-only conflicts with one-line",
			command: "implementations",
			args:    []string{"--symbol", traversaltest.ImplSymbol, "--location-only", "--one-line"},
		},
		{
			name:    "implementations location-only rejects name",
			command: "implementations",
			args:    []string{"--name", "Runnable", "--location-only"},
		},
		{
			name:    "implementations stray positional before symbol",
			command: "implementations",
			args:    []string{"stray", "--symbol", traversaltest.ImplSymbol},
		},
		{
			name:    "implementations stray positional after symbol",
			command: "implementations",
			args:    []string{"--symbol", traversaltest.ImplSymbol, "stray"},
		},
		{
			name:    "implementations wrong query flag",
			command: "implementations",
			args:    []string{"--prefix", "github.com/liza-mas/"},
		},
		{
			name:    "packages stray positional",
			command: "packages",
			args:    []string{"stray"},
		},
		{
			name:    "packages missing prefix value",
			command: "packages",
			args:    []string{"--prefix"},
		},
		{
			name:    "packages empty prefix",
			command: "packages",
			args:    []string{"--prefix", ""},
		},
		{
			name:    "packages flag-shaped prefix",
			command: "packages",
			args:    []string{"--prefix", "--name"},
		},
		{
			name:    "packages duplicate prefix",
			command: "packages",
			args:    []string{"--prefix", "github.com/liza-mas/", "--prefix", "github.com/sourcegraph/"},
		},
		{
			name:    "packages unknown trailing flag",
			command: "packages",
			args:    []string{"--prefix", "github.com/liza-mas/", "--unknown"},
		},
		{
			name:    "packages stray positional before prefix",
			command: "packages",
			args:    []string{"stray", "--prefix", "github.com/liza-mas/"},
		},
		{
			name:    "packages stray positional after prefix",
			command: "packages",
			args:    []string{"--prefix", "github.com/liza-mas/", "stray"},
		},
		{
			name:    "packages wrong query flag",
			command: "packages",
			args:    []string{"--name", "Supervisor"},
		},
		{
			name:    "graph-export missing symbol value",
			command: "graph-export",
			args:    []string{"--symbol"},
		},
		{
			name:    "graph-export flag-shaped package prefix",
			command: "graph-export",
			args:    []string{"--package-prefix", "--name"},
		},
		{
			name:    "graph-export rejects json flag",
			command: "graph-export",
			args:    []string{"--json"},
		},
		{
			name:    "graph-export rejects markdown flag",
			command: "graph-export",
			args:    []string{"--markdown"},
		},
		{
			name:    "graph-export missing output value",
			command: "graph-export",
			args:    []string{"-o"},
		},
		{
			name:    "graph-export flag-shaped output value",
			command: "graph-export",
			args:    []string{"-o", "--name"},
		},
		{
			name:    "graph-export duplicate output",
			command: "graph-export",
			args:    []string{"-o", "first.json", "-o", "second.json"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			fixture := traversaltest.LoadSharedFixture(t)
			var stdout bytes.Buffer
			var stderr bytes.Buffer
			args := []string{test.command, "--index", fixture.IndexPath}
			args = append(args, test.args...)

			status := run(args, &stdout, &stderr)

			if status != runtimecontract.StatusUsage {
				t.Fatalf("%s invalid args status = %d, want %d; stdout = %q; stderr = %q", test.command, status, runtimecontract.StatusUsage, stdout.String(), stderr.String())
			}
			if stdout.String() != "" {
				t.Fatalf("stdout = %q, want empty", stdout.String())
			}
			if stderr.String() == "" {
				t.Fatal("stderr is empty, want usage diagnostic")
			}
		})
	}
}

func TestRunProductionSymbolsMissingNameRemainsUsageFailure(t *testing.T) {
	t.Parallel()

	fixture := traversaltest.LoadSharedFixture(t)
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	status := run([]string{"symbols", "--index", fixture.IndexPath}, &stdout, &stderr)

	if status != runtimecontract.StatusUsage {
		t.Fatalf("symbols missing --name status = %d, want %d", status, runtimecontract.StatusUsage)
	}
	if stdout.String() != "" {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "missing --name") {
		t.Fatalf("stderr = %q, want missing --name diagnostic", stderr.String())
	}
}

func TestRunProductionReferencesSymbolUsageFailures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "missing symbol",
			args: nil,
			want: "missing --symbol or --name",
		},
		{
			name: "empty symbol",
			args: []string{"--symbol", ""},
			want: "--symbol requires a value",
		},
		{
			name: "location-only missing symbol",
			args: []string{"--location-only"},
			want: "--location-only requires --symbol",
		},
		{
			name: "location-only rejects name",
			args: []string{"--name", "Alpha", "--location-only"},
			want: "--location-only cannot be used with --name",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			fixture := traversaltest.LoadSharedFixture(t)
			var stdout bytes.Buffer
			var stderr bytes.Buffer
			args := []string{"references", "--index", fixture.IndexPath}
			args = append(args, test.args...)

			status := run(args, &stdout, &stderr)

			if status != runtimecontract.StatusUsage {
				t.Fatalf("references invalid args status = %d, want %d", status, runtimecontract.StatusUsage)
			}
			if stdout.String() != "" {
				t.Fatalf("stdout = %q, want empty", stdout.String())
			}
			if !strings.Contains(stderr.String(), test.want) {
				t.Fatalf("stderr = %q, want diagnostic containing %q", stderr.String(), test.want)
			}
		})
	}
}

func TestRunProductionPackagesInvalidFlagsRemainUsageFailures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "unknown flag",
			args: []string{"--name", "Supervisor"},
			want: "packages only accepts --prefix",
		},
		{
			name: "prefix missing value",
			args: []string{"--prefix"},
			want: "--prefix requires a value",
		},
		{
			name: "duplicate prefix",
			args: []string{"--prefix", "github.com/liza-mas/", "--prefix", "github.com/sourcegraph/"},
			want: "--prefix can only be provided once",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			fixture := traversaltest.LoadSharedFixture(t)
			var stdout bytes.Buffer
			var stderr bytes.Buffer
			args := []string{"packages", "--index", fixture.IndexPath}
			args = append(args, test.args...)

			status := run(args, &stdout, &stderr)

			if status != runtimecontract.StatusUsage {
				t.Fatalf("packages invalid args status = %d, want %d", status, runtimecontract.StatusUsage)
			}
			if stdout.String() != "" {
				t.Fatalf("stdout = %q, want empty", stdout.String())
			}
			if !strings.Contains(stderr.String(), test.want) {
				t.Fatalf("stderr = %q, want diagnostic containing %q", stderr.String(), test.want)
			}
		})
	}
}

func TestRunProductionImplementationsMissingSymbolRemainsUsageFailure(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "missing symbol",
			args: nil,
			want: "missing --symbol or --name",
		},
		{
			name: "empty symbol",
			args: []string{"--symbol", ""},
			want: "--symbol requires a value",
		},
		{
			name: "location-only missing symbol",
			args: []string{"--location-only"},
			want: "--location-only requires --symbol",
		},
		{
			name: "location-only rejects name",
			args: []string{"--name", "Runnable", "--location-only"},
			want: "--location-only cannot be used with --name",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			fixture := traversaltest.LoadSharedFixture(t)
			var stdout bytes.Buffer
			var stderr bytes.Buffer
			args := []string{"implementations", "--index", fixture.IndexPath}
			args = append(args, test.args...)

			status := run(args, &stdout, &stderr)

			if status != runtimecontract.StatusUsage {
				t.Fatalf("implementations invalid args status = %d, want %d", status, runtimecontract.StatusUsage)
			}
			if stdout.String() != "" {
				t.Fatalf("stdout = %q, want empty", stdout.String())
			}
			if !strings.Contains(stderr.String(), test.want) {
				t.Fatalf("stderr = %q, want diagnostic containing %q", stderr.String(), test.want)
			}
		})
	}
}

type openFailureLoader struct {
	paths []string
}

func (loader *openFailureLoader) Load(indexPath string) (any, error) {
	loader.paths = append(loader.paths, indexPath)

	return nil, errors.New("selected index cannot be opened: deterministic loader-open failure")
}

type boundaryHandler struct {
	command string
	calls   int
	loaded  any
	args    []string
}

func (handler *boundaryHandler) Handle(loadedIndex any, args []string) (any, error) {
	handler.calls++
	handler.loaded = loadedIndex
	handler.args = slices.Clone(args)

	loaded := loadedIndex.(runtimecontract.LoadedIndex)

	return map[string]string{
		"command": handler.command,
		"tool":    loaded.Index.GetMetadata().GetToolInfo().GetName(),
	}, nil
}

func newBoundaryHandlers() map[string]cli.Handler {
	handlers := make(map[string]cli.Handler, len(documentedQueryCommands()))
	for _, command := range documentedQueryCommands() {
		handlers[command] = &boundaryHandler{command: command}
	}

	return handlers
}

func runWithTestRuntime(
	args []string,
	loader cli.Loader,
	handlers map[string]cli.Handler,
	stdout io.Writer,
	stderr io.Writer,
) runtimecontract.Status {
	return cli.NewRuntime(loader, handlers).Run(args, stdout, stderr)
}

func runWithProductionLoader(
	args []string,
	handlers map[string]cli.Handler,
	stdout io.Writer,
	stderr io.Writer,
) runtimecontract.Status {
	return cli.NewProductionRuntime(handlers).Run(args, stdout, stderr)
}

func documentedQueryCommands() []string {
	return []string{"symbols", "references", "implementations", "packages", "graph", "callers", "callees", "impact", "graph-export"}
}

func documentedCommandArgs(command string, indexPath string) []string {
	args := []string{command, "--index", indexPath}

	return append(args, documentedQueryArgs(command)...)
}

func documentedQueryArgs(command string) []string {
	switch command {
	case "symbols":
		return []string{"--name", "Supervisor"}
	case "references", "implementations", "graph", "callers", "callees", "impact":
		return []string{"--symbol", "scip-go gomod example.com/repo . pkg/Foo#"}
	case "packages":
		return []string{"--prefix", "example.com"}
	case "graph-export":
		return []string{"--package-prefix", "example.com"}
	default:
		return nil
	}
}

func assertIndexLoadFailure(
	t *testing.T,
	status runtimecontract.Status,
	stdout *bytes.Buffer,
	stderr *bytes.Buffer,
) {
	t.Helper()

	if status != runtimecontract.StatusIndexLoad {
		t.Fatalf("status = %d, want %d", status, runtimecontract.StatusIndexLoad)
	}
	if stdout.String() != "" {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if stderr.String() == "" {
		t.Fatal("stderr is empty, want index-loading diagnostic")
	}
}

func assertNoBoundaryHandlerCalls(t *testing.T, handlers map[string]cli.Handler) {
	t.Helper()

	for command, handler := range handlers {
		recorder := handler.(*boundaryHandler)
		if recorder.calls != 0 {
			t.Fatalf("%s handler calls = %d, want 0", command, recorder.calls)
		}
	}
}

func assertOtherBoundaryHandlersNotCalled(t *testing.T, handlers map[string]cli.Handler, selectedCommand string) {
	t.Helper()

	for command, handler := range handlers {
		if command == selectedCommand {
			continue
		}

		recorder := handler.(*boundaryHandler)
		if recorder.calls != 0 {
			t.Fatalf("%s handler calls = %d, want 0", command, recorder.calls)
		}
	}
}

func assertSingleJSONCommand(t *testing.T, output []byte, command string) {
	t.Helper()

	decoder := json.NewDecoder(bytes.NewReader(output))
	var got map[string]string
	if err := decoder.Decode(&got); err != nil {
		t.Fatalf("stdout JSON decode failed: %v; output = %q", err, output)
	}
	if got["command"] != command {
		t.Fatalf("stdout JSON command = %q, want %q", got["command"], command)
	}
	if got["tool"] != command {
		t.Fatalf("stdout JSON tool = %q, want %q", got["tool"], command)
	}

	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		t.Fatalf("stdout contains extra JSON or non-JSON content after first value: %v", err)
	}
}

func assertProductionJSONMatchesGolden(t *testing.T, output []byte, goldenFile string, expectedProjectRoot string) {
	t.Helper()

	got := decodeJSONValue(t, output)
	want := readDiscoveryGoldenJSONValue(t, goldenFile)
	alignProjectRoot(t, got, want, expectedProjectRoot)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("production JSON value = %#v, want golden %#v", got, want)
	}
}

func assertProductionJSONMatchesReferenceGolden(t *testing.T, output []byte, goldenFile string, expectedProjectRoot string) {
	t.Helper()

	got := decodeJSONValue(t, output)
	want := readReferenceGoldenJSONValue(t, goldenFile)
	alignProjectRoot(t, got, want, expectedProjectRoot)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("production JSON value = %#v, want golden %#v", got, want)
	}
}

func readDiscoveryGoldenJSONValue(t *testing.T, goldenFile string) any {
	t.Helper()

	payload, err := os.ReadFile(filepath.Join("..", "..", "internal", "query", "discovery", "testdata", "golden", goldenFile))
	if err != nil {
		t.Fatalf("read discovery golden file %q: %v", goldenFile, err)
	}

	return decodeJSONValue(t, payload)
}

func assertProductionImplementationsJSONMatchesGolden(t *testing.T, output []byte, goldenFile string, expectedProjectRoot string) {
	t.Helper()

	got := decodeJSONValue(t, output)
	want := readImplementationsGoldenJSONValue(t, goldenFile)
	alignProjectRoot(t, got, want, expectedProjectRoot)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("production implementations JSON value = %#v, want golden %#v", got, want)
	}
}

func readImplementationsGoldenJSONValue(t *testing.T, goldenFile string) any {
	t.Helper()

	payload, err := os.ReadFile(filepath.Join("..", "..", "internal", "query", "implementations", "testdata", "golden", goldenFile))
	if err != nil {
		t.Fatalf("read implementations golden file %q: %v", goldenFile, err)
	}

	return decodeJSONValue(t, payload)
}

func readReferenceGoldenJSONValue(t *testing.T, goldenFile string) any {
	t.Helper()

	payload, err := os.ReadFile(filepath.Join("..", "..", "internal", "query", "references", "testdata", "golden", goldenFile))
	if err != nil {
		t.Fatalf("read references golden file %q: %v", goldenFile, err)
	}

	return decodeJSONValue(t, payload)
}

func decodeJSONValue(t *testing.T, payload []byte) any {
	t.Helper()

	decoder := json.NewDecoder(bytes.NewReader(payload))
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		t.Fatalf("decode JSON payload %q: %v", payload, err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		t.Fatalf("JSON payload %q contains extra content: %v", payload, err)
	}

	return decoded
}

func alignProjectRoot(t *testing.T, got any, want any, expectedProjectRoot string) {
	t.Helper()

	gotObject, gotOK := got.(map[string]any)
	wantObject, wantOK := want.(map[string]any)
	if !gotOK || !wantOK {
		return
	}
	if expectedProjectRoot == "" {
		if _, exists := gotObject["project_root"]; exists {
			t.Fatalf("project_root = %#v, want field absent", gotObject["project_root"])
		}
		return
	}
	assertProjectRootField(t, gotObject, expectedProjectRoot)
	wantObject["project_root"] = expectedProjectRoot
}

func assertProjectRootField(t *testing.T, payload map[string]any, expectedProjectRoot string) {
	t.Helper()

	if payload["project_root"] != expectedProjectRoot {
		t.Fatalf("project_root = %#v, want %q", payload["project_root"], expectedProjectRoot)
	}
}

func withoutProjectRootHeader(output string) string {
	if !strings.HasPrefix(output, "# project_root=") {
		return output
	}
	_, rest, found := strings.Cut(output, "\n")
	if !found {
		return ""
	}
	return rest
}

func assertStringArrayField(t *testing.T, payload map[string]any, field string, want []string) {
	t.Helper()

	values, ok := payload[field].([]any)
	if !ok {
		t.Fatalf("%s = %T, want array", field, payload[field])
	}

	got := make([]string, 0, len(values))
	for _, value := range values {
		text, ok := value.(string)
		if !ok {
			t.Fatalf("%s entry = %T, want string", field, value)
		}
		got = append(got, text)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s = %v, want %v", field, got, want)
	}
}

func assertSymbolResultArrayField(t *testing.T, payload map[string]any, field string, want []string) {
	t.Helper()

	values, ok := payload[field].([]any)
	if !ok {
		t.Fatalf("%s = %T, want array", field, payload[field])
	}

	got := make([]string, 0, len(values))
	for _, value := range values {
		object, ok := value.(map[string]any)
		if !ok {
			t.Fatalf("%s entry = %T, want object", field, value)
		}
		symbol, ok := object["symbol"].(string)
		if !ok {
			t.Fatalf("%s entry symbol = %T, want string", field, object["symbol"])
		}
		got = append(got, symbol)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s symbols = %v, want %v", field, got, want)
	}
}

func assertQuerySymbol(t *testing.T, query any, want string) {
	t.Helper()

	object, ok := query.(map[string]any)
	if !ok {
		t.Fatalf("query = %T, want object", query)
	}
	if got, ok := object["symbol"].(string); !ok || got != want {
		t.Fatalf("query = %#v, want symbol %q", query, want)
	}
}

func assertExportNodeClosure(t *testing.T, rawNodes []any, rawEdges []any) {
	t.Helper()
	nodes := map[string]bool{}
	for _, rawNode := range rawNodes {
		node := rawNode.(map[string]any)
		id, ok := node["id"].(string)
		if !ok || id == "" {
			t.Fatalf("node = %#v, want non-empty id", node)
		}
		nodes[id] = true
	}
	for _, rawEdge := range rawEdges {
		edge := rawEdge.(map[string]any)
		source := edge["source"].(string)
		target := edge["target"].(string)
		if !nodes[source] {
			t.Fatalf("edge source %q has no matching node", source)
		}
		if !nodes[target] {
			t.Fatalf("edge target %q has no matching node", target)
		}
	}
}

func writeImplementationNameFixtureIndex(t *testing.T) string {
	t.Helper()

	const (
		targetSymbol         = "scip-go gomod example.com/name . api/Runnable#"
		implementationSymbol = "scip-go gomod example.com/name . impl/ConcreteDoer#"
	)

	payload, err := proto.Marshal(&scip.Index{
		Metadata: &scip.Metadata{
			ToolInfo: &scip.ToolInfo{Name: "implementation-name-fixture"},
		},
		Documents: []*scip.Document{
			{
				RelativePath: "api/doer.go",
				Symbols: []*scip.SymbolInformation{
					{
						Symbol:      targetSymbol,
						DisplayName: "Runnable",
					},
				},
			},
			{
				RelativePath: "impl/concrete.go",
				Symbols: []*scip.SymbolInformation{
					{
						Symbol:      implementationSymbol,
						DisplayName: "ConcreteDoer",
						Relationships: []*scip.Relationship{
							{Symbol: targetSymbol, IsImplementation: true},
						},
					},
				},
				Occurrences: []*scip.Occurrence{
					{
						Symbol:      implementationSymbol,
						Range:       []int32{3, 2, 12},
						SymbolRoles: int32(scip.SymbolRole_Definition),
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("proto.Marshal(implementation name fixture) error = %v", err)
	}

	return writeSelectedIndexBytes(t, payload)
}

func writeSelectedIndexBytes(t *testing.T, contents []byte) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "selected.scip")
	if err := os.WriteFile(path, contents, 0o600); err != nil {
		t.Fatalf("os.WriteFile(%q) error = %v", path, err)
	}

	return path
}

func writeValidSelectedSCIPIndex(t *testing.T, toolName string) string {
	t.Helper()

	indexBytes, err := proto.Marshal(&scip.Index{
		Metadata: &scip.Metadata{
			ToolInfo: &scip.ToolInfo{
				Name:    toolName,
				Version: "v1",
			},
			TextDocumentEncoding: scip.TextEncoding_UTF8,
		},
	})
	if err != nil {
		t.Fatalf("proto.Marshal(valid SCIP index) error = %v", err)
	}

	return writeSelectedIndexBytes(t, indexBytes)
}

func writeAggregateInputIndex(t *testing.T, repoRoot string, sourceRoot string, relativePath string, symbol string) string {
	t.Helper()

	indexBytes, err := proto.Marshal(&scip.Index{
		Metadata: &scip.Metadata{
			ProjectRoot:          "file://" + filepath.ToSlash(filepath.Join(repoRoot, filepath.FromSlash(sourceRoot))),
			TextDocumentEncoding: scip.TextEncoding_UTF8,
			ToolInfo: &scip.ToolInfo{
				Name:    "scip-typescript",
				Version: "test",
			},
		},
		Documents: []*scip.Document{
			{
				RelativePath: relativePath,
				Language:     "typescript",
				Symbols: []*scip.SymbolInformation{
					{Symbol: symbol, DisplayName: "Fixture"},
				},
				Occurrences: []*scip.Occurrence{
					{
						Symbol:      symbol,
						Range:       []int32{1, 2, 3},
						SymbolRoles: int32(scip.SymbolRole_Definition),
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("proto.Marshal(aggregate input) error = %v", err)
	}

	return writeSelectedIndexBytes(t, indexBytes)
}

func readSCIPIndex(t *testing.T, path string) *scip.Index {
	t.Helper()

	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("os.ReadFile(%q) error = %v", path, err)
	}
	index := &scip.Index{}
	if err := proto.Unmarshal(payload, index); err != nil {
		t.Fatalf("proto.Unmarshal(%q) error = %v", path, err)
	}
	return index
}

func aggregateDocumentPaths(index *scip.Index) []string {
	paths := make([]string, 0, len(index.GetDocuments()))
	for _, document := range index.GetDocuments() {
		paths = append(paths, document.GetRelativePath())
	}
	return paths
}

func assertSelectedIndexBytes(t *testing.T, path string, want []byte) {
	t.Helper()

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("os.ReadFile(%q) error = %v", path, err)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("selected index bytes after run = %v, want unchanged %v", got, want)
	}
}
