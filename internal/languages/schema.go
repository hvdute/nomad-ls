package languages

import (
	hclSchema "github.com/hashicorp/hcl-lang/schema"
	"github.com/loczek/nomad-ls/internal/schema"
	"github.com/loczek/nomad-ls/internal/schema/volume/csi"
	"github.com/loczek/nomad-ls/internal/schema/volume/dynamic"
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
	NomadVolume:            schema.NomadVolume,
}

// ToSchema returns the body schema for a document kind and its content. There
// is no fallback: an unknown kind reports an error instead of receiving the
// job schema.
//
// Volume documents use the content because their schema depends on the `type`
// attribute and on whether the file is a `volume create` or a `volume
// register` specification. Other kinds ignore the content.
func ToSchema(lang LanguageID, content []byte) (hclSchema.BodySchema, error) {
	switch lang {
	case NomadVolume:
		return volumeSchema(content), nil
	case NomadCSIVolume:
		return csiVolumeSchema(content), nil
	case NomadDynamicHostVolume:
		return hostVolumeSchema(content), nil
	}

	if schema, ok := schemaMap[lang]; ok {
		return *schema, nil
	}

	return hclSchema.BodySchema{}, &UnsupportedFileError{LanguageID: string(lang)}
}

// volumeSchema selects the CSI or dynamic host volume schema from the `type`
// attribute.
func volumeSchema(content []byte) hclSchema.BodySchema {
	switch contentStringAttribute(content, "type") {
	case "csi":
		return csiVolumeSchema(content)
	case "host":
		return hostVolumeSchema(content)
	default:
		return *schema.NomadVolume
	}
}

// csiVolumeSchema selects `volume create` or `volume register` semantics.
// `external_id` is register-only, so its presence identifies a registration
// file.
func csiVolumeSchema(content []byte) hclSchema.BodySchema {
	if contentHasAttribute(content, "external_id") {
		return *csi.RegisterSchema
	}

	return *csi.CreateSchema
}

// hostVolumeSchema selects `volume create` or `volume register` semantics.
// `host_path` is register-only, so its presence identifies a registration
// file. `node_id` is not used for detection because a create file may target
// a node as well.
func hostVolumeSchema(content []byte) hclSchema.BodySchema {
	if contentHasAttribute(content, "host_path") {
		return *dynamic.RegisterSchema
	}

	return *dynamic.CreateSchema
}

func contentStringAttribute(content []byte, name string) string {
	body := parseBody(content)
	if body == nil {
		return ""
	}

	value, _ := stringAttribute(body, name)

	return value
}

func contentHasAttribute(content []byte, name string) bool {
	body := parseBody(content)
	if body == nil {
		return false
	}

	_, ok := body.Attributes[name]

	return ok
}
