package dynamodb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/aluedtke7/cloudCommander/internal/userfile"
)

// Operator compares an attribute with a value.
type Operator string

const (
	Equal          Operator = "="
	NotEqual       Operator = "<>"
	Less           Operator = "<"
	LessOrEqual    Operator = "<="
	Greater        Operator = ">"
	GreaterOrEqual Operator = ">="
	Between        Operator = "between"
	BeginsWith     Operator = "beginsWith"
	// The others are only for filters.
	Contains  Operator = "contains"
	Exists    Operator = "exists"
	NotExists Operator = "notExists"
)

// Condition is what an attribute must be like.
type Condition struct {
	// Name is that of an attribute. In a filter, a.b is b in the map a.
	Name string `json:"name"`
	// Type is that of a key: S, N or B. A filter finds text and numbers alike.
	Type     string   `json:"type"`
	Operator Operator `json:"operator"`
	Value    string   `json:"value"`
	// To is the end for Between.
	To string `json:"to"`
}

// Query says which items to look for.
type Query struct {
	Table string `json:"table"`
	// Index is empty for the table itself.
	Index string `json:"index"`
	// Scan reads everything, whatever the keys. Otherwise, Keys are needed.
	Scan bool `json:"scan"`
	// Keys are all attributes of the partition, and then some of those that sort
	// it. Only the last one may have another operator than Equal.
	Keys    []Condition `json:"keys"`
	Filters []Condition `json:"filters"`
	// Descending begins with the last item of the partition.
	Descending bool `json:"descending"`
}

// ItemPage is a part of the items that a query has found.
type ItemPage struct {
	// Items are in the JSON of DynamoDB.
	Items []string `json:"items"`
	// Read is how many items AWS has looked at. The filter applies after that.
	Read int `json:"read"`
	// Units are what AWS charges for.
	Units float64 `json:"units"`
	// Next continues the query. It is empty if there is nothing more.
	Next string `json:"next"`
}

// plainPage is how many items the app reads at once without a filter. With one, it
// lets AWS read a megabyte, as most items may not match.
const plainPage = 100

var errNoKeys = errors.New("DynamoDB: a query needs the partition key")

// Items returns a page of what a query finds. It makes a single request, because AWS
// charges for everything it reads. next is that of the page before, or empty.
func (s *Service) Items(ctx context.Context, stageID string, query Query, next string) (ItemPage, error) {
	c, err := s.client(stageID)
	if err != nil {
		return ItemPage{}, err
	}
	var start map[string]types.AttributeValue
	if next != "" {
		if start, err = decodeItem(next); err != nil {
			return ItemPage{}, err
		}
	}
	e := newExpression()
	filter, err := e.filter(query.Filters)
	if err != nil {
		return ItemPage{}, err
	}
	var limit *int32
	if filter == nil {
		limit = aws.Int32(plainPage)
	}
	var index *string
	if query.Index != "" {
		index = &query.Index
	}
	if query.Scan {
		out, err := c.dynamoDB.Scan(ctx, &dynamodb.ScanInput{
			TableName: &query.Table, IndexName: index, FilterExpression: filter, Limit: limit, ExclusiveStartKey: start,
			ExpressionAttributeNames: e.usedNames(), ExpressionAttributeValues: e.usedValues(), ReturnConsumedCapacity: types.ReturnConsumedCapacityTotal,
		})
		if err != nil {
			return ItemPage{}, err
		}
		return newItemPage(out.Items, out.ScannedCount, out.ConsumedCapacity, out.LastEvaluatedKey)
	}
	keys, err := e.keys(query.Keys)
	if err != nil {
		return ItemPage{}, err
	}
	out, err := c.dynamoDB.Query(ctx, &dynamodb.QueryInput{
		TableName: &query.Table, IndexName: index, KeyConditionExpression: &keys, FilterExpression: filter, Limit: limit, ExclusiveStartKey: start, ScanIndexForward: aws.Bool(!query.Descending),
		ExpressionAttributeNames: e.usedNames(), ExpressionAttributeValues: e.usedValues(), ReturnConsumedCapacity: types.ReturnConsumedCapacityTotal,
	})
	if err != nil {
		return ItemPage{}, err
	}
	return newItemPage(out.Items, out.ScannedCount, out.ConsumedCapacity, out.LastEvaluatedKey)
}

func newItemPage(items []map[string]types.AttributeValue, read int32, used *types.ConsumedCapacity, last map[string]types.AttributeValue) (ItemPage, error) {
	page := ItemPage{Items: make([]string, len(items)), Read: int(read)}
	for i, item := range items {
		text, err := encodeItem(item)
		if err != nil {
			return ItemPage{}, err
		}
		page.Items[i] = text
	}
	if used != nil {
		page.Units = aws.ToFloat64(used.CapacityUnits)
	}
	if len(last) > 0 {
		next, err := encodeItem(last)
		if err != nil {
			return ItemPage{}, err
		}
		page.Next = next
	}
	return page, nil
}

var errNoItem = errors.New("DynamoDB: the item does not exist any more")

// Item returns a whole item, given its key in the JSON of DynamoDB. An index may
// only have some of the attributes.
func (s *Service) Item(ctx context.Context, stageID, table, key string) (string, error) {
	c, err := s.client(stageID)
	if err != nil {
		return "", err
	}
	attributes, err := decodeItem(key)
	if err != nil {
		return "", err
	}
	out, err := c.dynamoDB.GetItem(ctx, &dynamodb.GetItemInput{TableName: &table, Key: attributes})
	if err != nil {
		return "", err
	}
	if out.Item == nil {
		return "", errNoItem
	}
	return encodeItem(out.Item)
}

// SaveItems writes items, as the frontend shows them in JSON, into the file that the
// user has chosen.
func (s *Service) SaveItems(path, text string) error {
	return userfile.Replace(path, func(w io.Writer) error {
		_, err := io.WriteString(w, text)
		return err
	})
}

// expression collects the names and values that conditions refer to. DynamoDB
// reserves many words, so no name is written out.
type expression struct {
	names  map[string]string
	values map[string]types.AttributeValue
}

func newExpression() *expression {
	return &expression{names: map[string]string{}, values: map[string]types.AttributeValue{}}
}

// AWS refuses empty maps.
func (e *expression) usedNames() map[string]string {
	if len(e.names) == 0 {
		return nil
	}
	return e.names
}

func (e *expression) usedValues() map[string]types.AttributeValue {
	if len(e.values) == 0 {
		return nil
	}
	return e.values
}

func (e *expression) name(name string) string {
	placeholder := fmt.Sprintf("#n%d", len(e.names))
	e.names[placeholder] = name
	return placeholder
}

// path returns the placeholders for an attribute that may be inside of maps.
func (e *expression) path(path string) string {
	parts := strings.Split(path, ".")
	for i, part := range parts {
		parts[i] = e.name(part)
	}
	return strings.Join(parts, ".")
}

func (e *expression) value(value types.AttributeValue) string {
	placeholder := fmt.Sprintf(":v%d", len(e.values))
	e.values[placeholder] = value
	return placeholder
}

func (e *expression) keys(conditions []Condition) (string, error) {
	if len(conditions) == 0 {
		return "", errNoKeys
	}
	var terms []string
	for _, c := range conditions {
		if !slices.Contains([]Operator{Equal, Less, LessOrEqual, Greater, GreaterOrEqual, Between, BeginsWith}, c.Operator) {
			return "", fmt.Errorf("DynamoDB: a key cannot be compared with %q", c.Operator)
		}
		value, err := keyValue(c.Type, c.Value)
		if err != nil {
			return "", err
		}
		var to types.AttributeValue
		if c.Operator == Between {
			if to, err = keyValue(c.Type, c.To); err != nil {
				return "", err
			}
		}
		terms = append(terms, e.compare(e.name(c.Name), c.Operator, value, to))
	}
	return strings.Join(terms, " AND "), nil
}

func (e *expression) compare(name string, operator Operator, value, to types.AttributeValue) string {
	switch operator {
	case Between:
		return fmt.Sprintf("%s BETWEEN %s AND %s", name, e.value(value), e.value(to))
	case BeginsWith:
		return fmt.Sprintf("begins_with(%s, %s)", name, e.value(value))
	case Contains:
		return fmt.Sprintf("contains(%s, %s)", name, e.value(value))
	default:
		return fmt.Sprintf("%s %s %s", name, operator, e.value(value))
	}
}

// filter returns nil without conditions.
func (e *expression) filter(conditions []Condition) (*string, error) {
	var terms []string
	for _, c := range conditions {
		term, err := e.filterTerm(c)
		if err != nil {
			return nil, err
		}
		terms = append(terms, term)
	}
	if len(terms) == 0 {
		return nil, nil
	}
	return aws.String(strings.Join(terms, " AND ")), nil
}

// filterTerm compares with everything that the text may stand for, as nobody knows
// whether an attribute has the number 5 or the text "5". Values of another type are
// never equal, greater or less.
func (e *expression) filterTerm(c Condition) (string, error) {
	if c.Name == "" || slices.Contains(strings.Split(c.Name, "."), "") {
		return "", fmt.Errorf("DynamoDB: %q is no attribute", c.Name)
	}
	name := e.path(c.Name)
	switch c.Operator {
	case Exists:
		return fmt.Sprintf("attribute_exists(%s)", name), nil
	case NotExists:
		return fmt.Sprintf("attribute_not_exists(%s)", name), nil
	case Equal, NotEqual, Less, LessOrEqual, Greater, GreaterOrEqual, Between, BeginsWith, Contains:
	default:
		return "", fmt.Errorf("DynamoDB: unknown comparison %q", c.Operator)
	}
	isNumber := c.Operator != BeginsWith && isNumber(c.Value) && (c.Operator != Between || isNumber(c.To))
	var pairs [][2]types.AttributeValue
	if c.Operator == Between && (isNumber && less(c.To, c.Value) || !isNumber && c.To < c.Value) {
		return "", fmt.Errorf("DynamoDB: %s has a range that ends before it begins", c.Name)
	}
	// As text, 100 comes before 9. AWS refuses such a range.
	if c.Operator != Between || c.Value <= c.To {
		pairs = append(pairs, [2]types.AttributeValue{&types.AttributeValueMemberS{Value: c.Value}, &types.AttributeValueMemberS{Value: c.To}})
	}
	if isNumber {
		pairs = append(pairs, [2]types.AttributeValue{&types.AttributeValueMemberN{Value: c.Value}, &types.AttributeValueMemberN{Value: c.To}})
	}
	if (c.Value == "true" || c.Value == "false") && (c.Operator == Equal || c.Operator == NotEqual) {
		pairs = append(pairs, [2]types.AttributeValue{&types.AttributeValueMemberBOOL{Value: c.Value == "true"}})
	}
	var terms []string
	for _, pair := range pairs {
		terms = append(terms, e.compare(name, c.Operator, pair[0], pair[1]))
	}
	if c.Operator == NotEqual {
		return "(" + strings.Join(terms, " AND ") + ")", nil
	}
	return "(" + strings.Join(terms, " OR ") + ")", nil
}

var number = regexp.MustCompile(`^[+-]?(\d*)\.?(\d*)(?:[eE]([+-]?\d+))?$`)

// isNumber reports whether DynamoDB takes a text for a number. It has 38 digits at
// most, and is less than 1E+126. The ID of a commit may look like a larger one.
func isNumber(text string) bool {
	parts := number.FindStringSubmatch(text)
	if parts == nil || parts[1]+parts[2] == "" {
		return false
	}
	exponent := 0
	if parts[3] != "" {
		var err error
		if exponent, err = strconv.Atoi(parts[3]); err != nil {
			return false
		}
	}
	digits := strings.TrimLeft(parts[1]+parts[2], "0")
	if digits == "" {
		return true
	}
	size := len(digits) - len(parts[2]) - 1 + exponent
	return len(strings.TrimRight(digits, "0")) <= 38 && size >= -130 && size <= 125
}

// less compares two texts for which isNumber is true.
func less(a, b string) bool {
	x, okX := new(big.Rat).SetString(a)
	y, okY := new(big.Rat).SetString(b)
	return okX && okY && x.Cmp(y) < 0
}

// recentQueries is how many the app remembers for a table.
const recentQueries = 5

func queriesKey(stageID, table string) string { return stageID + "|" + table }

// RecentQueries returns what the user has looked for in a table, latest first.
func (s *Service) RecentQueries(stageID, table string) []Query {
	return append([]Query{}, s.queries.Get(queriesKey(stageID, table))...)
}

// RememberQuery puts a query in front of the recent ones, and returns them all.
func (s *Service) RememberQuery(stageID string, query Query) ([]Query, error) {
	all := slices.DeleteFunc(s.RecentQueries(stageID, query.Table), func(q Query) bool { return q.equals(query) })
	all = append([]Query{query}, all...)
	all = all[:min(len(all), recentQueries)]
	return all, s.queries.Set(queriesKey(stageID, query.Table), all)
}

func (q Query) equals(other Query) bool {
	return q.Table == other.Table && q.Index == other.Index && q.Scan == other.Scan && q.Descending == other.Descending &&
		slices.Equal(q.Keys, other.Keys) && slices.Equal(q.Filters, other.Filters)
}
