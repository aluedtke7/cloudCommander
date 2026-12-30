package sns

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"net/netip"
	"slices"
	"strings"
)

// match says whether something fits. The order matters: all conditions together
// are as good as the worst of them, and alternatives as good as the best.
type match int

const (
	differs match = iota
	// unclear is for what the documentation of SNS leaves open.
	unclear
	matches
)

func matchIf(ok bool) match {
	if ok {
		return matches
	}
	return differs
}

func (m match) opposite() match { return matches - m }

// result is a match with the key that has decided it.
type result struct {
	match
	key     string
	missing bool
}

// matcher evaluates filter policies as described in
// https://docs.aws.amazon.com/sns/latest/dg/sns-subscription-filter-policies.html
type matcher struct {
	// attributes is true if the message is its attributes, and not its content.
	attributes bool
	empty      bool
}

// all checks a message against every key of a policy.
func (m matcher) all(policy, message map[string]any, path string) result {
	worst := result{match: matches}
	for _, name := range slices.Sorted(maps.Keys(policy)) {
		var r result
		if alternatives, ok := alternativesIn(name, policy[name]); ok {
			r = m.any(alternatives, message, path)
		} else {
			r = m.key(policy[name], message, name, path+name)
		}
		if r.match < worst.match {
			worst = r
		}
	}
	return worst
}

// any checks a message against alternatives of which one is enough.
func (m matcher) any(alternatives []map[string]any, message map[string]any, path string) result {
	best := m.all(alternatives[0], message, path)
	for _, alternative := range alternatives[1:] {
		if r := m.all(alternative, message, path); r.match > best.match {
			best = r
		}
	}
	return best
}

// operators are the words that make an object a condition.
var operators = []string{"anything-but", "cidr", "equals-ignore-case", "exists", "numeric", "prefix", "suffix", "wildcard"}

// alternativesIn returns what "$or" offers. Under the conditions of AWS only, as
// it is a key like any other otherwise.
func alternativesIn(name string, rule any) ([]map[string]any, bool) {
	list, ok := rule.([]any)
	if name != "$or" || !ok || len(list) < 2 {
		return nil, false
	}
	alternatives := make([]map[string]any, len(list))
	for i, entry := range list {
		if alternatives[i], ok = entry.(map[string]any); !ok {
			return nil, false
		}
		for _, operator := range operators {
			if _, reserved := alternatives[i][operator]; reserved {
				return nil, false
			}
		}
	}
	return alternatives, true
}

// key checks one key of a message. path is its name with those it is nested in.
func (m matcher) key(rule any, message map[string]any, name, path string) result {
	value, present := message[name]
	switch rule := rule.(type) {
	case []any:
		best := differs
		for _, condition := range rule {
			best = max(best, m.condition(condition, value, present))
		}
		return result{best, path, !present}
	case map[string]any:
		nested, isObject := value.(map[string]any)
		if m.attributes || present && !isObject {
			break
		}
		return m.all(rule, nested, path+".")
	}
	return result{match: unclear, key: path}
}

// condition checks a value against one entry in the list of a key.
func (m matcher) condition(condition, value any, present bool) match {
	if operator, argument, ok := operatorIn(condition); ok && operator == "exists" {
		return m.exists(argument, value, present)
	}
	if !present {
		return differs
	}
	switch value := value.(type) {
	case []any:
		// One element that fits is enough, also for anything-but.
		best := differs
		for _, element := range value {
			best = max(best, single(condition, element))
		}
		return best
	default:
		return single(condition, value)
	}
}

func (m matcher) exists(argument, value any, present bool) match {
	want, ok := argument.(bool)
	switch {
	case !ok:
		return unclear
	case !present:
		// Without any attribute, AWS does not even look for a missing one.
		return matchIf(!want && (!m.attributes || !m.empty))
	}
	switch value := value.(type) {
	case map[string]any:
		return unclear // exists is only for the ends of a structure
	case nil:
		return emptyExists(want)
	case string:
		if value == "" {
			return emptyExists(want)
		}
	case []any:
		if len(value) == 0 {
			return emptyExists(want)
		}
	}
	return matchIf(want)
}

// emptyExists is about a key without a value. It does not count as one that
// exists, but AWS does not say whether it is missing.
func emptyExists(want bool) match {
	if want {
		return differs
	}
	return unclear
}

// operatorIn returns the operator of a condition, unless it is a plain value.
func operatorIn(condition any) (operator string, argument any, ok bool) {
	object, isObject := condition.(map[string]any)
	if !isObject || len(object) != 1 {
		return "", nil, false
	}
	for operator, argument = range object {
	}
	return operator, argument, true
}

// single checks a value that is no list against a condition.
func single(condition, value any) match {
	switch value.(type) {
	case []any, map[string]any:
		return unclear
	}
	operator, argument, ok := operatorIn(condition)
	if !ok {
		return equals(condition, value)
	}
	switch operator {
	case "anything-but":
		return anythingBut(argument, value)
	case "numeric":
		return numeric(argument, value)
	default:
		return textual(operator, argument, value)
	}
}

// equals compares with a plain value.
func equals(want, value any) match {
	switch want.(type) {
	case []any, map[string]any:
		return unclear
	}
	a, aIsNumber := want.(json.Number)
	b, bIsNumber := value.(json.Number)
	if aIsNumber && bIsNumber {
		return compareNumbers("=", a, b)
	}
	if want == value {
		return matches
	}
	// AWS does not say whether the text "5" fits the number 5, or "true" fits true.
	if fmt.Sprintf("%T", want) != fmt.Sprintf("%T", value) && fmt.Sprint(want) == fmt.Sprint(value) {
		return unclear
	}
	return differs
}

func anythingBut(argument, value any) match {
	switch argument := argument.(type) {
	case []any:
		if len(argument) == 0 {
			return unclear
		}
		best := differs
		for _, unwanted := range argument {
			best = max(best, equals(unwanted, value))
		}
		return best.opposite()
	case map[string]any:
		operator, pattern, ok := operatorIn(argument)
		if _, isText := value.(string); !ok || !isText {
			return unclear
		}
		return textual(operator, pattern, value).opposite()
	default:
		return equals(argument, value).opposite()
	}
}

// textual checks a text against an operator for texts.
func textual(operator string, argument, value any) match {
	pattern, ok := argument.(string)
	if !ok || !slices.Contains(operators, operator) {
		return unclear
	}
	text, ok := value.(string)
	if !ok {
		return differs
	}
	switch operator {
	case "prefix":
		return matchIf(strings.HasPrefix(text, pattern))
	case "suffix":
		return matchIf(strings.HasSuffix(text, pattern))
	case "equals-ignore-case":
		return matchIf(strings.EqualFold(text, pattern))
	case "wildcard":
		return wildcard(pattern, text)
	case "cidr":
		network, err := netip.ParsePrefix(pattern)
		if err != nil {
			return unclear
		}
		address, err := netip.ParseAddr(text)
		return matchIf(err == nil && network.Contains(address))
	}
	return unclear
}

// wildcard checks a text against a pattern in which * stands for any text.
func wildcard(pattern, text string) match {
	if strings.Contains(pattern, `\`) {
		return unclear // AWS does not say how to escape
	}
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return matchIf(pattern == text)
	}
	rest, ok := strings.CutPrefix(text, parts[0])
	if !ok {
		return differs
	}
	last := len(parts) - 1
	for _, part := range parts[1:last] {
		if _, rest, ok = strings.Cut(rest, part); !ok {
			return differs
		}
	}
	return matchIf(strings.HasSuffix(rest, parts[last]))
}

// numeric checks a number against comparisons, such as [">", 0, "<=", 150].
func numeric(argument, value any) match {
	comparisons, ok := argument.([]any)
	if !ok || len(comparisons) == 0 || len(comparisons)%2 != 0 {
		return unclear
	}
	number, ok := value.(json.Number)
	if text, isText := value.(string); isText {
		if _, looksLikeOne := parse(text).(json.Number); looksLikeOne {
			return unclear
		}
	}
	if !ok {
		return differs
	}
	worst := matches
	for pair := range slices.Chunk(comparisons, 2) {
		operator, isText := pair[0].(string)
		limit, isNumber := pair[1].(json.Number)
		if !isText || !isNumber {
			return unclear
		}
		worst = min(worst, compareNumbers(operator, limit, number))
	}
	return worst
}

// mostNumber is how large numbers may be that AWS promises to compare.
const mostNumber = 1e9

func compareNumbers(operator string, limit, number json.Number) match {
	a, errA := number.Float64()
	b, errB := limit.Float64()
	if errA != nil || errB != nil || math.Abs(a) > mostNumber || math.Abs(b) > mostNumber {
		return unclear
	}
	switch operator {
	case "=":
		return matchIf(a == b)
	case "<":
		return matchIf(a < b)
	case "<=":
		return matchIf(a <= b)
	case ">":
		return matchIf(a > b)
	case ">=":
		return matchIf(a >= b)
	}
	return unclear
}
