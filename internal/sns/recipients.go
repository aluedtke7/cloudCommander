package sns

import (
	"encoding/json"
	"strings"
)

// Answer says whether a subscription gets a message.
type Answer string

const (
	Yes Answer = "yes"
	No  Answer = "no"
	// Unsure is the answer where AWS does not document what it does.
	Unsure Answer = "unsure"
)

// Reason says why a subscription does not get a message, or why that is unclear.
type Reason string

const (
	ReasonNone Reason = ""
	// ReasonPending means that nobody has confirmed the subscription.
	ReasonPending Reason = "pending"
	// ReasonMissing and ReasonDifferent are about the key in the message.
	ReasonMissing   Reason = "missing"
	ReasonDifferent Reason = "different"
	// ReasonNoJSON means that the filter looks at the content, which is no JSON.
	ReasonNoJSON Reason = "noJSON"
	// ReasonUnknown means that the filter could not be read.
	ReasonUnknown Reason = "unknown"
)

// Recipient says whether a subscription gets a message.
type Recipient struct {
	Answer Answer `json:"answer"`
	Reason Reason `json:"reason"`
	// Key is what the reason is about, with dots between nested ones.
	Key string `json:"key"`
}

// Recipients tells which subscriptions would get a message, in the same order. It
// does not ask AWS, as that has no way to try out a filter.
func (s *Service) Recipients(subscriptions []SubscriptionDetails, draft Draft) []Recipient {
	found := make([]Recipient, len(subscriptions))
	for i, subscription := range subscriptions {
		found[i] = recipient(subscription, draft)
	}
	return found
}

func recipient(s SubscriptionDetails, draft Draft) Recipient {
	switch {
	case s.Pending:
		return Recipient{Answer: No, Reason: ReasonPending}
	case s.Error != "":
		return Recipient{Answer: Unsure, Reason: ReasonUnknown}
	case s.FilterPolicy == "":
		return Recipient{Answer: Yes}
	}
	policy, ok := parse(s.FilterPolicy).(map[string]any)
	if !ok {
		return Recipient{Answer: Unsure, Reason: ReasonUnknown}
	}
	var m matcher
	var message map[string]any
	switch s.FilterScope {
	case ScopeAttributes:
		m.attributes = true
		if message, ok = attributeValues(draft.Attributes); !ok {
			return Recipient{Answer: Unsure, Reason: ReasonUnknown}
		}
	case ScopeBody:
		if !json.Valid([]byte(draft.Body)) {
			return Recipient{Answer: No, Reason: ReasonNoJSON}
		}
		if message, ok = parse(draft.Body).(map[string]any); !ok {
			return Recipient{Answer: Unsure, Reason: ReasonNoJSON}
		}
	default:
		return Recipient{Answer: Unsure, Reason: ReasonUnknown}
	}
	m.empty = len(message) == 0
	r := m.all(policy, message, "")
	switch r.match {
	case matches:
		return Recipient{Answer: Yes}
	case unclear:
		return Recipient{Answer: Unsure, Reason: ReasonUnknown, Key: r.key}
	}
	reason := ReasonDifferent
	if r.missing {
		reason = ReasonMissing
	}
	return Recipient{Answer: No, Reason: reason, Key: r.key}
}

// attributeValues returns the attributes as if they were JSON. It fails if one of
// them does not fit its type, which AWS would refuse.
func attributeValues(attributes []Attribute) (map[string]any, bool) {
	values := map[string]any{}
	for _, a := range attributes {
		switch a.Type {
		case TypeString:
			values[a.Name] = a.Value
		case TypeNumber:
			number, ok := parse(strings.TrimSpace(a.Value)).(json.Number)
			if !ok {
				return nil, false
			}
			values[a.Name] = number
		case TypeArray:
			list, ok := parse(a.Value).([]any)
			if !ok {
				return nil, false
			}
			values[a.Name] = list
		default:
			return nil, false
		}
	}
	return values, true
}

// notJSON is what parse returns for other text. It is no null, which is JSON.
type notJSON struct{}

// parse reads JSON and keeps numbers as they are written.
func parse(text string) any {
	if !json.Valid([]byte(text)) {
		return notJSON{}
	}
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil {
		return notJSON{}
	}
	return value
}
