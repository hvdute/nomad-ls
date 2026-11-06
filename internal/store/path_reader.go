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
		Functions:  funcs.Functions,
		Validators: p.validators(),
	}, nil
}

// validators returns the enabled validator groups for the current settings.
func (p *Store) validators() []validator.Validator {
	p.mu.RLock()
	settings := p.validation
	p.mu.RUnlock()

	validators := make([]validator.Validator, 0, 10)
	if settings.AttributeTypes {
		validators = append(validators, custom_validators.AttributeType{})
	}
	if settings.AllowedValues {
		validators = append(validators, custom_validators.AllowedValues{})
	}
	if settings.JobRules {
		validators = append(validators, custom_validators.JobRules{})
	}
	if settings.Deprecated {
		validators = append(validators, custom_validators.Deprecated{})
	}
	if settings.Schema {
		validators = append(validators,
			validator.BlockLabelsLength{},
			validator.MaxBlocks{},
			validator.MinBlocks{},
			validator.MissingRequiredAttribute{},
			validator.UnexpectedAttribute{},
			validator.UnexpectedBlock{},
		)
	}

	return validators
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
