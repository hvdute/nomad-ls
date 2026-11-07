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

// PathContext implements [decoder.PathReader]. It returns a cached context
// while the document, the workspace index, and the validator settings are
// unchanged.
func (p *Store) PathContext(path lang.Path) (*decoder.PathContext, error) {
	file, err := p.GetFile(path.Path)
	if err != nil {
		return nil, err
	}

	documentRevision := file.Revision()
	referencesRevision := file.ReferencesRevision()

	p.mu.RLock()
	cached, ok := p.pathContexts[path.Path]
	indexRevision := p.indexRevision
	settingsRevision := p.settingsRevision
	p.mu.RUnlock()

	if ok && cached.documentRevision == documentRevision &&
		cached.referencesRevision == referencesRevision &&
		cached.indexRevision == indexRevision && cached.settingsRevision == settingsRevision {
		return cached.context, nil
	}

	context, err := p.buildPathContext(path, file)
	if err != nil {
		return nil, err
	}

	p.mu.Lock()
	if p.indexRevision == indexRevision && p.settingsRevision == settingsRevision {
		p.pathContexts[path.Path] = cachedPathContext{
			documentRevision:   documentRevision,
			referencesRevision: referencesRevision,
			indexRevision:      indexRevision,
			settingsRevision:   settingsRevision,
			context:            context,
		}
	}
	p.mu.Unlock()

	return context, nil
}

func (p *Store) buildPathContext(path lang.Path, file *Document) (*decoder.PathContext, error) {
	langID := languages.LanguageID(path.LanguageID)
	langSchema, err := languages.ToSchema(langID, file.Content())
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
		Validators: p.validators(langID),
	}, nil
}

// validators returns the enabled validator groups for a document kind.
func (p *Store) validators(langID languages.LanguageID) []validator.Validator {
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

		// Nomad rejects an ACL policy that declares no policy blocks.
		if langID == languages.NomadACL {
			validators = append(validators, custom_validators.ACLPolicy{})
		}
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
