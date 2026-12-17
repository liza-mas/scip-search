package aggregate

import (
	"fmt"
	"strings"
)

type nestedDocumentOwnership struct {
	roots []string
	// Remember displaced claims so a later input at the same root still
	// fails, even when a deeper input has already won the path.
	claims map[string]map[string]int
}

func (ownership nestedDocumentOwnership) preferIncoming(path string, current, incoming int) (bool, error) {
	currentRoot, incomingRoot := ownership.roots[current], ownership.roots[incoming]
	preferIncoming := strictlyUnderRoot(currentRoot, incomingRoot) && strictlyUnderRoot(incomingRoot, path)
	keepCurrent := strictlyUnderRoot(incomingRoot, currentRoot) && strictlyUnderRoot(currentRoot, path)
	if !preferIncoming && !keepCurrent {
		return false, duplicateDocumentPath(path)
	}

	claims := ownership.claims[path]
	if claims == nil {
		claims = map[string]int{currentRoot: current}
		ownership.claims[path] = claims
	}
	if previous, ok := claims[incomingRoot]; ok && previous != incoming {
		return false, duplicateDocumentPath(path)
	}
	claims[incomingRoot] = incoming
	return preferIncoming, nil
}

func strictlyUnderRoot(root, candidate string) bool {
	return candidate != root && (root == "." || strings.HasPrefix(candidate, root+"/"))
}

func duplicateDocumentPath(path string) ValidationError {
	return NewValidationError(fmt.Sprintf("duplicate aggregate document path %q", path))
}
