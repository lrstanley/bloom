# c
package authz
import rego.v1
default allow := false
allow if {
	input.user == "admin"
	some r in data.roles
	count(r) > 1
}
