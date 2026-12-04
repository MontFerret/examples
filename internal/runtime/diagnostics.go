package runtime

import (
	"fmt"
	"strings"

	"github.com/MontFerret/ferret/v2"
)

type diagnosticError struct{ error }

func (e diagnosticError) Unwrap() error { return e.error }
func (e diagnosticError) Error() string { return formatDiagnostic(e.error) }

func stage(operation string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%s: %w", operation, diagnosticError{err})
}

// Use Native snippets when present and keep sibling errors from joined outcomes.
func formatDiagnostic(err error) string {
	switch wrapped := err.(type) {
	case interface{ Format() string }:
		return ferret.FormatError(err)
	case interface{ Unwrap() []error }:
		var messages []string
		for _, child := range wrapped.Unwrap() {
			messages = append(messages, formatDiagnostic(child))
		}

		return strings.Join(messages, "\n")
	case interface{ Unwrap() error }:
		child := wrapped.Unwrap()
		if child != nil {
			if prefix, ok := strings.CutSuffix(err.Error(), child.Error()); ok {
				return prefix + formatDiagnostic(child)
			}
		}
	}

	return err.Error()
}
