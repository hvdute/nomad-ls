package validation

import (
	"context"
	"fmt"

	"github.com/hashicorp/hcl-lang/decoder"
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/reference"
	"github.com/hashicorp/hcl/v2"
)

// UnreferencedOrigins returns a diagnostic for every var.* or local.*
// reference which has no matching declaration in the file.
//
// External variable files are not part of the current single-file scope, so
// the diagnostic tells the user how to declare the value.
func UnreferencedOrigins(ctx context.Context, pathCtx *decoder.PathContext) lang.DiagnosticsMap {
	diagsMap := make(lang.DiagnosticsMap)

	for _, origin := range pathCtx.ReferenceOrigins {
		localOrigin, ok := origin.(reference.LocalOrigin)
		if !ok {
			continue
		}

		address := localOrigin.Address()
		if len(address) == 0 {
			continue
		}

		firstStep := address[0].String()
		if firstStep != "var" && firstStep != "local" {
			continue
		}

		if _, ok := pathCtx.ReferenceTargets.Match(localOrigin); ok {
			continue
		}

		fileName := origin.OriginRange().Filename
		diagsMap[fileName] = diagsMap[fileName].Append(&hcl.Diagnostic{
			Severity: hcl.DiagError,
			Summary:  fmt.Sprintf("No declaration found for %q", address),
			Detail:   missingDeclarationDetail(firstStep, address),
			Subject:  origin.OriginRange().Ptr(),
		})
	}

	return diagsMap
}

func missingDeclarationDetail(kind string, address lang.Address) string {
	name := addressStepName(address[len(address)-1])

	switch kind {
	case "var":
		return fmt.Sprintf("An input variable named %q is not declared in this file. Declare it in a \"variable\" or \"variables\" block, or pass it with -var-file when running the job.", name)
	case "local":
		return fmt.Sprintf("A local value named %q is not declared in this file. Declare it in a \"locals\" block.", name)
	default:
		return fmt.Sprintf("No declaration was found for %q in this file.", address)
	}
}

// addressStepName returns the bare name of an address step, without the dot
// that AttrStep.String adds.
func addressStepName(step lang.AddressStep) string {
	switch s := step.(type) {
	case lang.RootStep:
		return s.Name
	case lang.AttrStep:
		return s.Name
	default:
		return step.String()
	}
}
