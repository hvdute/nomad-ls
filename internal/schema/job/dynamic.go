package job

import "github.com/hashicorp/hcl-lang/schema"

// withDynamicBlocks enables dynamic blocks on the body and on every body
// reachable from it, so that `dynamic "block" { content { ... } }` is accepted
// anywhere inside a job specification.
func withDynamicBlocks(body *schema.BodySchema) *schema.BodySchema {
	enableDynamicBlocks(body, make(map[*schema.BodySchema]struct{}))

	return body
}

func enableDynamicBlocks(body *schema.BodySchema, seen map[*schema.BodySchema]struct{}) {
	if body == nil {
		return
	}
	if _, ok := seen[body]; ok {
		return
	}
	seen[body] = struct{}{}

	if body.Extensions == nil {
		body.Extensions = &schema.BodyExtensions{}
	}
	body.Extensions.DynamicBlocks = true

	for _, block := range body.Blocks {
		enableDynamicBlocks(block.Body, seen)

		for _, dependentBody := range block.DependentBody {
			enableDynamicBlocks(dependentBody, seen)
		}
	}
}
