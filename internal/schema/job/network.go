package job

import (
	"github.com/hashicorp/hcl-lang/lang"
	"github.com/hashicorp/hcl-lang/schema"
	"github.com/zclconf/go-cty/cty"
)

var NetworkSchema = &schema.BodySchema{
	Attributes: map[string]*schema.AttributeSchema{
		"mbits": {
			Description: lang.Markdown("Specifies the bandwidth required in MBits."),
			DefaultValue: schema.DefaultValue{
				Value: cty.NumberIntVal(10),
			},
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Number},
				schema.AnyExpression{OfType: cty.Number},
			},
			IsOptional:   true,
			IsDeprecated: true,
		},
		"mode": {
			Description: lang.Markdown("Specifies the network mode. The supported modes are:\n\n- [`host`](https://developer.hashicorp.com/nomad/docs/job-specification/network#host) - The allocation uses the host network namespace.\n- [`bridge`](https://developer.hashicorp.com/nomad/docs/job-specification/network#bridge) - The allocation runs in a network namespace bridged to the host.\n- [`none`](https://developer.hashicorp.com/nomad/docs/job-specification/network#none) - The allocation runs in an isolated network namespace with no connectivity.\n- `cni/<name>` - The allocation uses the named [CNI](https://developer.hashicorp.com/nomad/docs/networking/cni) network configuration.\n\nCompletion offers the fixed modes and the `cni/` prefix; replace the prefix with the name of a network configured on the client."),
			DefaultValue: schema.DefaultValue{
				Value: cty.StringVal("host"),
			},
			Constraint: schema.OneOf{
				schema.LiteralValue{Value: cty.StringVal("host")},
				schema.LiteralValue{Value: cty.StringVal("bridge")},
				schema.LiteralValue{Value: cty.StringVal("none")},
				schema.LiteralValue{
					Value:       cty.StringVal("cni/"),
					Description: lang.Markdown("Prefix for a CNI network. Replace the trailing slash with the name of a network configured on the client."),
				},
				schema.AnyExpression{OfType: cty.String},
			},
			IsOptional: true,
		},
		"hostname": {
			Description: lang.Markdown("The hostname assigned to the network namespace. This is currently only supported using the [Docker driver](https://developer.hashicorp.com/nomad/docs/job-declare/task-driver/docker) and when the [mode](https://developer.hashicorp.com/nomad/docs/job-specification/network#mode) is set to [`bridge`](https://developer.hashicorp.com/nomad/docs/job-specification/network#bridge). This parameter supports [interpolation](https://developer.hashicorp.com/nomad/docs/reference/runtime-variable-interpolation)."),
			DefaultValue: schema.DefaultValue{
				Value: cty.StringVal(""),
			},
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsOptional: true,
		},
		"device": {
			Description: lang.Markdown("Specifies the host network device to use for this network.\n\nThis is an undocumented API field: it is accepted by Nomad but is not described in the job specification documentation."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsOptional: true,
		},
		"cidr": {
			Description: lang.Markdown("Specifies the CIDR of the network to use for this network.\n\nThis is an undocumented API field: it is accepted by Nomad but is not described in the job specification documentation."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsOptional: true,
		},
		"ip": {
			Description: lang.Markdown("Specifies the IP address to use for this network.\n\nThis is an undocumented API field: it is accepted by Nomad but is not described in the job specification documentation."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsOptional: true,
		},
	},
	Blocks: map[string]*schema.BlockSchema{
		"port": {
			Description: lang.Markdown("Specifies a TCP/UDP port allocation and can be used to specify both dynamic ports and reserved ports."),
			Body:        PortSchema,
			Labels: []*schema.LabelSchema{
				{
					Name: "name",
				},
			},
		},
		"dns": {
			Description: lang.Markdown("Sets the DNS configuration for the allocations. By default all task drivers will inherit DNS configuration from the client host. DNS configuration is only supported on Linux clients at this time. Note that if you are using a `mode=\"cni/*`, these values will override any DNS configuration the CNI plugins return."),
			Body:        DnsSchema,
		},
		"cni": {
			Description: lang.Markdown("Sets the custom CNI arguments for a network configuration per allocation, for use with `mode=\"cni/*`."),
			Body:        CniSchema,
		},
	},
}

var PortSchema = &schema.BodySchema{
	Attributes: map[string]*schema.AttributeSchema{
		"static": {
			Description: lang.Markdown("Specifies the static TCP/UDP port to allocate. If omitted, a dynamic port is chosen. We do not recommend using static ports, except for system or specialized jobs like load balancers."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Number},
				schema.AnyExpression{OfType: cty.Number},
			},
			IsOptional: true,
		},
		"to": {
			Description: lang.Markdown("Applicable when using \"bridge\" mode to configure port to map to inside the task's network namespace. Omitting this field or setting it to `-1` sets the mapped port equal to the dynamic port allocated by the scheduler. The `NOMAD_PORT_<label>` environment variable will contain the `to` value."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Number},
				schema.AnyExpression{OfType: cty.Number},
			},
			IsOptional: true,
		},
		"host_network": {
			Description: lang.Markdown("Designates the host network name to use when allocating the port. When port mapping the host port will only forward traffic to the matched host network address."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.String},
				schema.AnyExpression{OfType: cty.String},
			},
			IsOptional: true,
		},
		"ignore_collision": {
			Description: lang.Markdown("If set to `true`, Nomad does not check whether the static port collides with another port allocation before placing the allocation. Defaults to `false`."),
			DefaultValue: schema.DefaultValue{
				Value: cty.BoolVal(false),
			},
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Bool},
				schema.AnyExpression{OfType: cty.Bool},
			},
			IsOptional: true,
		},
	},
}

var DnsSchema = &schema.BodySchema{
	Attributes: map[string]*schema.AttributeSchema{
		"servers": {
			Description: lang.Markdown("Sets the DNS nameservers the allocation uses for name resolution."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.List(cty.String)},
				schema.AnyExpression{OfType: cty.List(cty.String)},
			},
			IsOptional: true,
		},
		"searches": {
			Description: lang.Markdown("Sets the search list for hostname lookup"),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.List(cty.String)},
				schema.AnyExpression{OfType: cty.List(cty.String)},
			},
			IsOptional: true,
		},
		"options": {
			Description: lang.Markdown("Sets internal resolver variables."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.List(cty.String)},
				schema.AnyExpression{OfType: cty.List(cty.String)},
			},
			IsOptional: true,
		},
	},
}

var CniSchema = &schema.BodySchema{
	Attributes: map[string]*schema.AttributeSchema{
		"args": {
			Description: lang.Markdown("Sets CNI arguments for network configuration. These get turned into `CNI_ARGS` per the [CNI spec](https://www.cni.dev/docs/spec/#parameters)."),
			Constraint: schema.OneOf{
				schema.LiteralType{Type: cty.Map(cty.String)},
				schema.AnyExpression{OfType: cty.Map(cty.String)},
			},
			IsOptional: true,
		},
	},
}
