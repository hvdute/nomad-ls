package store

import (
	"context"

	"github.com/hashicorp/hcl-lang/decoder"
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/validator"
	"github.com/hashicorp/hcl/v2"
	funcs "github.com/loczek/nomad-ls/internal/function"
	"github.com/loczek/nomad-ls/internal/languages"
	custom_validators "github.com/loczek/nomad-ls/internal/validators"
)

var _ decoder.PathReader = (*Store)(nil)

// PathContext implements [decoder.PathReader].
func (p *Store) PathContext(path lang.Path) (*decoder.PathContext, error) {
	langID := languages.LanguageID(path.LanguageID)
	langSchema, err := languages.ToSchema(langID)
	if err != nil {
		return nil, err
	}

	file, err := p.GetFile(path.Path)
	if err != nil {
		return nil, err
	}

	targets, origins := file.References()
	targets = append(targets, p.VariableTargets(path.Path)...)

	return &decoder.PathContext{
		Schema:           &langSchema,
		ReferenceOrigins: origins,
		ReferenceTargets: targets,
		Files: map[string]*hcl.File{
			path.Path: file.HCL(),
		},
		Functions: funcs.Functions,
		Validators: []validator.Validator{
			custom_validators.AttributeType{},
			custom_validators.AllowedValues{},
			custom_validators.JobRules{},
			custom_validators.Deprecated{},
			validator.BlockLabelsLength{},
			validator.MaxBlocks{},
			validator.MinBlocks{},
			validator.MissingRequiredAttribute{},
			validator.UnexpectedAttribute{},
			validator.UnexpectedBlock{},
		},
	}, nil
}

// Paths implements [decoder.PathReader].
func (p *Store) Paths(ctx context.Context) []lang.Path {
	var paths []lang.Path

	for path, val := range p.Files() {
		paths = append(paths, lang.Path{
			Path:       path,
			LanguageID: string(val.LanguageID()),
		})
	}

	return paths
}
