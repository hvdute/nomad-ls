package languages

import (
	hclSchema "github.com/hashicorp/hcl-lang/schema"
	"github.com/loczek/nomad-ls/internal/schema"
)

var schemaMap = map[LanguageID]*hclSchema.BodySchema{
	NomadACL:               schema.NomadACL,
	NomadAgent:             schema.NomadAgent,
	NomadCSIVolume:         schema.NomadCSIVolume,
	NomadDynamicHostVolume: schema.NomadDynamicHostVolume,
	NomadJob:               schema.NomadJob,
	NomadJobVars:           schema.NomadJobVars,
	NomadNapespace:         schema.NomadNamespace,
	NomadNodePool:          schema.NomadNodePool,
	NomadResourceQuota:     schema.NomadResourceQuota,
	NomadVariable:          schema.NomadVariable,
}

// ToSchema returns the body schema for a document kind. There is no fallback:
// an unknown kind reports an error instead of receiving the job schema.
func ToSchema(lang LanguageID) (hclSchema.BodySchema, error) {
	if schema, ok := schemaMap[lang]; ok {
		return *schema, nil
	}

	return hclSchema.BodySchema{}, &UnsupportedFileError{LanguageID: string(lang)}
}
