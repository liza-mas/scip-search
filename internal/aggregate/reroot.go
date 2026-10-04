package aggregate

import (
	"fmt"
	"strings"

	"github.com/scip-code/scip/bindings/go/scip"
	"google.golang.org/protobuf/proto"

	"scip-search/internal/scipindex"
)

type RerootOptions struct {
	IndexPath   string
	ProjectRoot string
	OutPath     string
}

func ParseRerootArgs(args []string) (RerootOptions, error) {
	var options RerootOptions
	for position := 0; position < len(args); position++ {
		arg := args[position]
		var target *string
		switch arg {
		case "--index":
			target = &options.IndexPath
		case "--project-root":
			target = &options.ProjectRoot
		case "--out":
			target = &options.OutPath
		default:
			return RerootOptions{}, NewValidationError(fmt.Sprintf("reroot only accepts --index, --project-root, and --out; got %s", arg))
		}
		value, ok := flagValue(args, &position)
		if !ok {
			return RerootOptions{}, NewValidationError(arg + " requires a value")
		}
		if *target != "" {
			return RerootOptions{}, NewValidationError(arg + " can only be provided once")
		}
		*target = value
	}
	if strings.TrimSpace(options.IndexPath) == "" {
		return RerootOptions{}, NewValidationError("missing --index")
	}
	if strings.TrimSpace(options.OutPath) == "" {
		return RerootOptions{}, NewValidationError("missing --out")
	}
	if _, _, err := normalizeProjectRoot(options.ProjectRoot); err != nil {
		return RerootOptions{}, err
	}
	return options, nil
}

// Reroot rewrites only metadata.project_root; documents keep their relative
// paths, so the output resolves against the new root.
func Reroot(options RerootOptions) error {
	_, projectRootURI, err := normalizeProjectRoot(options.ProjectRoot)
	if err != nil {
		return err
	}
	if err := rejectOutputInputCollision(options.OutPath, []Pair{{IndexPath: options.IndexPath}}); err != nil {
		return err
	}
	loaded, err := scipindex.NewLoader().LoadIndex(options.IndexPath)
	if err != nil {
		return err
	}
	index := loaded.Index
	if index.Metadata == nil {
		index.Metadata = &scip.Metadata{}
	}
	index.Metadata.ProjectRoot = projectRootURI
	indexBytes, err := proto.MarshalOptions{Deterministic: true}.Marshal(index)
	if err != nil {
		return err
	}
	return writeFileAtomically(options.OutPath, indexBytes)
}
