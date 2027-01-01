package uses

import (
	"regexp"
	"slices"
	"strings"
)

// HostsIn returns the host names in a value that match a pattern, for Names.Part. An
// address may have a password in it, which must not be kept.
func HostsIn(value string, pattern *regexp.Regexp) string {
	return strings.ToLower(strings.Join(pattern.FindAllString(value, -1), " "))
}

// HasHost reports whether a variable with a value of HostsIn has one of the hosts.
// What ECS hands over at the start is the name of a parameter or a secret.
func (r Reference) HasHost(hosts []string) bool {
	return !r.AtStart && slices.ContainsFunc(strings.Fields(r.Value), func(host string) bool { return slices.Contains(hosts, host) })
}
