package job

import "github.com/hashicorp/hcl-lang/schema"

const (
	docsBase       = "https://developer.hashicorp.com/nomad/docs/job-specification/"
	dockerDocsURL  = "https://developer.hashicorp.com/nomad/docs/deploy/task-driver/docker"
	autoscalerDocs = "https://developer.hashicorp.com/nomad/tools/autoscaling/policy"
)

// blockDocsURLs maps a block type to the page that documents it. Every block
// reachable from the job schema has an entry so that hover output always
// carries a documentation link.
var blockDocsURLs = map[string]string{
	"action":                       docsBase + "action",
	"add":                          docsBase + "gateway",
	"affinity":                     docsBase + "affinity",
	"artifact":                     docsBase + "artifact",
	"bind_options":                 dockerDocsURL,
	"canary_meta":                  docsBase + "service",
	"change_script":                docsBase + "change_script",
	"check":                        docsBase + "check",
	"check_restart":                docsBase + "check_restart",
	"cni":                          docsBase + "network#cni-parameters",
	"config":                       docsBase + "task",
	"connect":                      docsBase + "connect",
	"consul":                       docsBase + "consul",
	"constraint":                   docsBase + "constraint",
	"cron":                         docsBase + "schedule",
	"csi_plugin":                   docsBase + "csi_plugin",
	"device":                       docsBase + "device",
	"dispatch_payload":             docsBase + "dispatch_payload",
	"disconnect":                   docsBase + "disconnect",
	"dns":                          docsBase + "network#dns-parameters",
	"driver_config":                dockerDocsURL,
	"env":                          docsBase + "env",
	"envoy_gateway_bind_addresses": docsBase + "gateway",
	"ephemeral_disk":               docsBase + "ephemeral_disk",
	"expose":                       docsBase + "expose",
	"gateway":                      docsBase + "gateway",
	"group":                        docsBase + "group",
	"header":                       docsBase + "check#header-block",
	"headers":                      docsBase + "artifact",
	"identity":                     docsBase + "identity",
	"ingress":                      docsBase + "gateway",
	"lifecycle":                    docsBase + "lifecycle",
	"link":                         docsBase + "ui",
	"listener":                     docsBase + "gateway",
	"logs":                         docsBase + "logs",
	"mesh":                         docsBase + "gateway",
	"mesh_gateway":                 docsBase + "upstreams",
	"meta":                         docsBase + "meta",
	"migrate":                      docsBase + "migrate",
	"mount":                        dockerDocsURL,
	"mount_options":                docsBase + "volume#mount_options",
	"multiregion":                  docsBase + "multiregion",
	"network":                      docsBase + "network",
	"numa":                         docsBase + "numa",
	"options":                      docsBase + "artifact",
	"parameterized":                docsBase + "parameterized",
	"path":                         docsBase + "expose#path-parameters",
	"periodic":                     docsBase + "periodic",
	"policy":                       autoscalerDocs,
	"port":                         docsBase + "network#port-parameters",
	"proxy":                        docsBase + "proxy",
	"region":                       docsBase + "multiregion",
	"request_headers":              docsBase + "gateway",
	"reschedule":                   docsBase + "reschedule",
	"resources":                    docsBase + "resources",
	"response_headers":             docsBase + "gateway",
	"restart":                      docsBase + "restart",
	"scaling":                      docsBase + "scaling",
	"schedule":                     docsBase + "schedule",
	"sds":                          docsBase + "gateway",
	"secret":                       docsBase + "secret",
	"service":                      docsBase + "service",
	"set":                          docsBase + "gateway",
	"sidecar_service":              docsBase + "sidecar_service",
	"sidecar_task":                 docsBase + "sidecar_task",
	"spread":                       docsBase + "spread",
	"strategy":                     docsBase + "multiregion",
	"tagged_addresses":             docsBase + "service",
	"target":                       docsBase + "spread#target",
	"task":                         docsBase + "task",
	"template":                     docsBase + "template",
	"terminating":                  docsBase + "gateway",
	"tls":                          docsBase + "gateway",
	"tmpfs_options":                dockerDocsURL,
	"transparent_proxy":            docsBase + "transparent_proxy",
	"ui":                           docsBase + "ui",
	"update":                       docsBase + "update",
	"upstreams":                    docsBase + "upstreams",
	"vault":                        docsBase + "vault",
	"volume":                       docsBase + "volume",
	"volume_mount":                 docsBase + "volume_mount",
	"volume_options":               dockerDocsURL,
	"auth":                         dockerDocsURL,
	"wait":                         docsBase + "template#wait",
	"weights":                      docsBase + "service",
}

// withDocsLinks sets a docs link on the body of every block reachable from
// the given body. Schemas which already carry a link are left untouched.
func withDocsLinks(body *schema.BodySchema) *schema.BodySchema {
	applyDocsLinks(body, make(map[*schema.BodySchema]struct{}))

	return body
}

func applyDocsLinks(body *schema.BodySchema, seen map[*schema.BodySchema]struct{}) {
	if body == nil {
		return
	}
	if _, ok := seen[body]; ok {
		return
	}
	seen[body] = struct{}{}

	for name, block := range body.Blocks {
		if block.Body != nil {
			if url, ok := blockDocsURLs[name]; ok {
				if block.Body.DocsLink == nil {
					block.Body.DocsLink = &schema.DocsLink{URL: url}
				}
				if block.Body.HoverURL == "" {
					block.Body.HoverURL = url
				}
			}
			applyDocsLinks(block.Body, seen)
		}

		for _, dependentBody := range block.DependentBody {
			applyDocsLinks(dependentBody, seen)
		}
	}
}
