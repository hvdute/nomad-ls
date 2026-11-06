package schemautils

// DeprecatedDiagnostic marks an hcl.Diagnostic as reporting deprecated
// configuration. The LSP layer uses it to attach the deprecation diagnostic
// tag.
//
// hcl.Diagnostic.Extra carries the marker so that validators do not have to
// rely on the diagnostic summary to communicate severity.
type DeprecatedDiagnostic struct{}
