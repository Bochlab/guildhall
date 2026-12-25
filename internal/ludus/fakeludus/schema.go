package fakeludus

// configSchema stands in for the JSON Schema that Ludus gives editors for a range config. It is written for the tests, and
// says what they need alone: Ludus's own is another work under another license, and is never copied here.
const configSchema = `{
	"type": "object", "additionalProperties": false, "required": ["ludus"],
	"properties": {
		"ludus": {"type": "array", "items": {"$ref": "#/definitions/VM"}},
		"router": {"type": "object"},
		"network": {"type": "object", "additionalProperties": false, "properties": {
			"inter_vlan_default": {"$ref": "#/definitions/Action"}, "external_default": {"$ref": "#/definitions/Action"},
			"wireguard_vlan_default": {"$ref": "#/definitions/Action"}, "always_blocked_networks": {"type": "array", "items": {"type": "string"}},
			"rules": {"type": "array", "items": {"type": "object", "additionalProperties": false,
				"required": ["name", "vlan_src", "vlan_dst", "protocol", "ports", "action"], "properties": {
				"name": {"type": "string"}, "vlan_src": {"$ref": "#/definitions/Net"}, "vlan_dst": {"$ref": "#/definitions/Net"},
				"ip_last_octet_src": {}, "ip_last_octet_dst": {}, "ports": {},
				"protocol": {"type": "string", "enum": ["tcp", "udp", "icmp", "all"]}, "action": {"$ref": "#/definitions/Action"}}}}}}
	},
	"definitions": {
		"Action": {"type": "string", "enum": ["ACCEPT", "REJECT", "DROP"]},
		"Net": {"anyOf": [{"type": "integer", "minimum": 2, "maximum": 255}, {"type": "string", "enum": ["public", "all", "wireguard"]}]},
		"VM": {"type": "object", "additionalProperties": false, "required": ["vm_name", "hostname", "template", "vlan", "ip_last_octet", "ram_gb", "cpus"],
			"oneOf": [{"required": ["windows"]}, {"required": ["linux"]}, {"required": ["macos"]}],
			"properties": {
				"vm_name": {"type": "string", "description": "What the VM is called"}, "hostname": {"type": "string"}, "template": {"type": "string", "description": "What the VM is made from"},
				"vlan": {"type": "integer", "minimum": 2, "maximum": 255, "description": "The network it is in"}, "ip_last_octet": {"type": "integer", "minimum": 1, "maximum": 253},
				"ram_gb": {"type": "number", "minimum": 1, "maximum": 4096, "description": "Memory"}, "ram_min_gb": {"type": "number"}, "cpus": {"type": "integer", "minimum": 1, "maximum": 512},
				"linux": {}, "windows": {"type": "object"}, "macos": {"type": "boolean"}, "roles": {"type": "array"}, "role_vars": {}, "full_clone": {"type": "boolean"},
				"domain": {"type": "object", "additionalProperties": false, "required": ["fqdn", "role"], "properties": {"fqdn": {"type": "string"}, "role": {"type": "string", "enum": ["primary-dc", "alt-dc", "member"]}}},
				"testing": {"type": "object"}, "dns_rewrites": {"type": "array", "items": {"type": "string"}}
			}}
	}
}`
