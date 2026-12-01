// Package ddb implements the DynamoDB Wails service: table management, item
// CRUD with pagination and batch operations with unprocessed-item retry.
package ddb

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/brein/awstool/internal/appx"
	"github.com/brein/awstool/internal/awscfg"
	"github.com/brein/awstool/internal/itemedit"
	"github.com/brein/awstool/internal/profile"
)

// KeyAttr describes one key attribute (S / N / B).
type KeyAttr struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// IndexInfo describes a GSI/LSI key schema.
type IndexInfo struct {
	Name     string   `json:"name"`
	HashKey  KeyAttr  `json:"hashKey"`
	RangeKey *KeyAttr `json:"rangeKey,omitempty"`
}

// TableInfo is the DescribeTable projection used by the UI.
type TableInfo struct {
	Name      string      `json:"name"`
	Status    string      `json:"status"`
	HashKey   KeyAttr     `json:"hashKey"`
	RangeKey  *KeyAttr    `json:"rangeKey,omitempty"`
	AttrDefs  []KeyAttr   `json:"attrDefs"`
	ItemCount int64       `json:"itemCount"`
	SizeBytes int64       `json:"sizeBytes"`
	CreatedAt int64       `json:"createdAt"` // unix ms
	GSIs      []IndexInfo `json:"gsis,omitempty"`
	LSIs      []IndexInfo `json:"lsis,omitempty"`
}

// GsiSpec is the create-table payload for one GSI.
type GsiSpec struct {
	Name     string   `json:"name"`
	HashKey  KeyAttr  `json:"hashKey"`
	RangeKey *KeyAttr `json:"rangeKey,omitempty"`
}

// FilterCondition describes one DynamoDB FilterExpression predicate.
type FilterCondition struct {
	Attr   string `json:"attr"`   // attribute name (dot-separated paths supported)
	Type   string `json:"type"`   // S | N | BOOL | NULL | B
	Op     string `json:"op"`     // = | <> | < | <= | > | >= | between | begins_with | contains | not_contains | exists | not_exists
	Value  string `json:"value"`  // primary operand (ignored for exists / not_exists / NULL)
	Value2 string `json:"value2"` // upper bound for between
}

// ScanResult is the shared shape of ScanItems / QueryItems responses.
type ScanResult struct {
	Items        []map[string]any `json:"items"` // DynamoDB JSON rows
	Count        int32            `json:"count"`
	ScannedCount int32            `json:"scannedCount"`
	NextToken    string           `json:"nextToken,omitempty"` // opaque LastEvaluatedKey
}

// UpdateOp is one SET/REMOVE operation of UpdateItem.
type UpdateOp struct {
	Op    string         `json:"op"` // SET | REMOVE
	Name  string         `json:"name"`
	Value map[string]any `json:"value,omitempty"` // DynamoDB JSON attribute for SET
}

// BatchWriteResult reports the outcome of BatchWriteItems.
type BatchWriteResult struct {
	Requested   int                `json:"requested"`
	Processed   int                `json:"processed"`
	Unprocessed []UnprocessedWrite `json:"unprocessed,omitempty"`
	Errors      []string           `json:"errors,omitempty"`
}

// UnprocessedWrite is one write request that remained unprocessed after retries.
type UnprocessedWrite struct {
	Type string         `json:"type"` // PUT | DELETE
	Item map[string]any `json:"item"` // full item for PUT, key for DELETE
}

// BatchGetResult reports the outcome of BatchGetItems.
type BatchGetResult struct {
	Items       []map[string]any `json:"items"`
	MissingKeys []map[string]any `json:"missingKeys,omitempty"`
	Errors      []string         `json:"errors,omitempty"`
}

// BatchProgress is emitted while a batch write/get runs.
type BatchProgress struct {
	Phase string `json:"phase"` // write | get
	Done  int    `json:"done"`
	Total int    `json:"total"`
	Err   string `json:"err,omitempty"`
}

// Service is the Wails service for DynamoDB operations.
type Service struct {
	store *profile.Store
}

// NewService wires the service to the profile store.
func NewService(store *profile.Store) *Service { return &Service{store: store} }

func (s *Service) client(ctx context.Context, connName string) (*dynamodb.Client, error) {
	p, err := s.store.GetDynamoDB(connName)
	if err != nil {
		return nil, err
	}
	return awscfg.DynamoDBClient(ctx, p)
}

// emit publishes batch progress; safe when the app is not running (tests).
func emit(ev BatchProgress) {
	appx.Emit("ddb:batch", ev)
}

// ConnTestResult reports a successful TestConn probe.
type ConnTestResult struct {
	Endpoint  string `json:"endpoint"`
	Tables    int32  `json:"tables"`
	Region    string `json:"region"`
	ElapsedMs int64  `json:"elapsedMs"`
}

// TestConn probes a connection with ListTables, so plain DynamoDB-compatible
// endpoints (DynamoDB Local, LocalStack) without STS still test fine.
func (s *Service) TestConn(c profile.AWSConn) (ConnTestResult, error) {
	ctx := context.Background()
	client, err := awscfg.DynamoDBClient(ctx, c)
	if err != nil {
		return ConnTestResult{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	start := time.Now()
	paginator := dynamodb.NewListTablesPaginator(client, &dynamodb.ListTablesInput{})
	var names []string
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return ConnTestResult{}, err
		}
		names = append(names, page.TableNames...)
	}
	return ConnTestResult{
		Endpoint:  c.EndpointURL,
		Region:    client.Options().Region,
		Tables:    int32(len(names)),
		ElapsedMs: time.Since(start).Milliseconds(),
	}, nil
}

// ListTables returns all table names in the region.
func (s *Service) ListTables(connName string) ([]string, error) {
	ctx := context.Background()
	client, err := s.client(ctx, connName)
	if err != nil {
		return nil, err
	}
	var out []string
	paginator := dynamodb.NewListTablesPaginator(client, &dynamodb.ListTablesInput{})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		out = append(out, page.TableNames...)
	}
	return out, nil
}

func keyAttrFromDef(name string, defs []types.AttributeDefinition) (string, bool) {
	for _, d := range defs {
		if d.AttributeName != nil && *d.AttributeName == name {
			return string(d.AttributeType), true
		}
	}
	return "", false
}

func attrFromScalar(s string, t string) types.AttributeValue {
	switch t {
	case "N":
		return &types.AttributeValueMemberN{Value: s}
	case "B":
		return &types.AttributeValueMemberB{Value: []byte(s)}
	default:
		return &types.AttributeValueMemberS{Value: s}
	}
}

func keyAttrsFromSchema(ks []types.KeySchemaElement, defs []types.AttributeDefinition) (KeyAttr, *KeyAttr, error) {
	var hash *KeyAttr
	var rng *KeyAttr
	for _, k := range ks {
		if k.AttributeName == nil || k.KeyType == "" {
			continue
		}
		t, ok := keyAttrFromDef(*k.AttributeName, defs)
		if !ok {
			return KeyAttr{}, nil, fmt.Errorf("attribute definition for %s missing", *k.AttributeName)
		}
		ka := KeyAttr{Name: *k.AttributeName, Type: t}
		if k.KeyType == types.KeyTypeHash {
			hash = &ka
		} else {
			rng = &ka
		}
	}
	if hash == nil {
		return KeyAttr{}, nil, fmt.Errorf("no HASH key in schema")
	}
	return *hash, rng, nil
}

// DescribeTable returns key schema, sizes and secondary indexes of a table.
func (s *Service) DescribeTable(connName, table string) (TableInfo, error) {
	ctx := context.Background()
	client, err := s.client(ctx, connName)
	if err != nil {
		return TableInfo{}, err
	}
	out, err := client.DescribeTable(ctx, &dynamodb.DescribeTableInput{TableName: &table})
	if err != nil {
		return TableInfo{}, err
	}
	t := out.Table
	hash, rng, err := keyAttrsFromSchema(t.KeySchema, t.AttributeDefinitions)
	if err != nil {
		return TableInfo{}, err
	}
	info := TableInfo{
		Name:      table,
		Status:    string(t.TableStatus),
		HashKey:   hash,
		RangeKey:  rng,
		ItemCount: int64(awsInt64(t.ItemCount)),
		SizeBytes: int64(awsInt64(t.TableSizeBytes)),
	}
	if t.CreationDateTime != nil {
		info.CreatedAt = t.CreationDateTime.UnixMilli()
	}
	for _, d := range t.AttributeDefinitions {
		info.AttrDefs = append(info.AttrDefs, KeyAttr{Name: *d.AttributeName, Type: string(d.AttributeType)})
	}
	for _, g := range t.GlobalSecondaryIndexes {
		gh, gr, err := keyAttrsFromSchema(g.KeySchema, t.AttributeDefinitions)
		if err != nil {
			continue
		}
		info.GSIs = append(info.GSIs, IndexInfo{Name: *g.IndexName, HashKey: gh, RangeKey: gr})
	}
	for _, l := range t.LocalSecondaryIndexes {
		lh, lr, err := keyAttrsFromSchema(l.KeySchema, t.AttributeDefinitions)
		if err != nil {
			continue
		}
		info.LSIs = append(info.LSIs, IndexInfo{Name: *l.IndexName, HashKey: lh, RangeKey: lr})
	}
	return info, nil
}

func awsInt64(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

// CreateTable creates a table with PAY_PER_REQUEST or PROVISIONED billing.
func (s *Service) CreateTable(connName, name string, hashKey KeyAttr, rangeKey *KeyAttr, billingMode string, rcu, wcu int64, gsis []GsiSpec) (TableInfo, error) {
	ctx := context.Background()
	client, err := s.client(ctx, connName)
	if err != nil {
		return TableInfo{}, err
	}
	defs := map[string]types.ScalarAttributeType{
		hashKey.Name: types.ScalarAttributeType(hashKey.Type),
	}
	ks := []types.KeySchemaElement{
		{AttributeName: &hashKey.Name, KeyType: types.KeyTypeHash},
	}
	if rangeKey != nil && rangeKey.Name != "" {
		defs[rangeKey.Name] = types.ScalarAttributeType(rangeKey.Type)
		ks = append(ks, types.KeySchemaElement{AttributeName: &rangeKey.Name, KeyType: types.KeyTypeRange})
	}

	input := &dynamodb.CreateTableInput{
		TableName:   &name,
		KeySchema:   ks,
		BillingMode: types.BillingMode(billingMode),
	}
	if billingMode == string(types.BillingModeProvisioned) {
		input.ProvisionedThroughput = &types.ProvisionedThroughput{
			ReadCapacityUnits:  &rcu,
			WriteCapacityUnits: &wcu,
		}
	}
	for _, g := range gsis {
		if g.Name == "" {
			continue
		}
		defs[g.HashKey.Name] = types.ScalarAttributeType(g.HashKey.Type)
		gks := []types.KeySchemaElement{{AttributeName: &g.HashKey.Name, KeyType: types.KeyTypeHash}}
		if g.RangeKey != nil && g.RangeKey.Name != "" {
			defs[g.RangeKey.Name] = types.ScalarAttributeType(g.RangeKey.Type)
			gks = append(gks, types.KeySchemaElement{AttributeName: &g.RangeKey.Name, KeyType: types.KeyTypeRange})
		}
		gsi := types.GlobalSecondaryIndex{
			IndexName:  &g.Name,
			KeySchema:  gks,
			Projection: &types.Projection{ProjectionType: types.ProjectionTypeAll},
		}
		// PROVISIONED billing requires per-index throughput; reuse the table's.
		if billingMode == string(types.BillingModeProvisioned) {
			rcuCopy, wcuCopy := rcu, wcu
			gsi.ProvisionedThroughput = &types.ProvisionedThroughput{
				ReadCapacityUnits:  &rcuCopy,
				WriteCapacityUnits: &wcuCopy,
			}
		}
		input.GlobalSecondaryIndexes = append(input.GlobalSecondaryIndexes, gsi)
	}
	for name, t := range defs {
		n := name
		input.AttributeDefinitions = append(input.AttributeDefinitions, types.AttributeDefinition{
			AttributeName: &n, AttributeType: t,
		})
	}
	if _, err := client.CreateTable(ctx, input); err != nil {
		return TableInfo{}, err
	}
	// LocalStack activates tables fast; real AWS needs a wait. Poll up to 30s.
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		info, err := s.DescribeTable(connName, name)
		if err == nil && info.Status == string(types.TableStatusActive) {
			return info, nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return TableInfo{}, fmt.Errorf("table %s did not become ACTIVE within 30s", name)
}

// DeleteTable removes a table.
func (s *Service) DeleteTable(connName, table string) error {
	ctx := context.Background()
	client, err := s.client(ctx, connName)
	if err != nil {
		return err
	}
	_, err = client.DeleteTable(ctx, &dynamodb.DeleteTableInput{TableName: &table})
	return err
}

func encodeToken(m map[string]types.AttributeValue) (string, error) {
	if len(m) == 0 {
		return "", nil
	}
	b, err := json.Marshal(itemedit.FromTyped(m))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func decodeToken(token string) (map[string]types.AttributeValue, error) {
	if token == "" {
		return nil, nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(token), &m); err != nil {
		return nil, fmt.Errorf("invalid page token: %w", err)
	}
	return itemedit.ToTyped(m)
}

func attrFromFilter(val, typ string) types.AttributeValue {
	switch typ {
	case "N":
		return &types.AttributeValueMemberN{Value: val}
	case "BOOL":
		return &types.AttributeValueMemberBOOL{Value: strings.EqualFold(strings.TrimSpace(val), "true")}
	case "NULL":
		return &types.AttributeValueMemberNULL{Value: true}
	case "B":
		return &types.AttributeValueMemberB{Value: []byte(val)}
	default:
		return &types.AttributeValueMemberS{Value: val}
	}
}

func buildFilterExpression(filters []FilterCondition, names map[string]string, values map[string]types.AttributeValue) (string, error) {
	if len(filters) == 0 {
		return "", nil
	}
	var clauses []string
	for idx, f := range filters {
		attr := strings.TrimSpace(f.Attr)
		if attr == "" {
			continue
		}
		parts := strings.Split(attr, ".")
		var refParts []string
		for segIdx, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			alias := fmt.Sprintf("#flt%d_%d", idx, segIdx)
			names[alias] = part
			refParts = append(refParts, alias)
		}
		if len(refParts) == 0 {
			continue
		}
		attrRef := strings.Join(refParts, ".")

		switch f.Op {
		case "exists":
			clauses = append(clauses, fmt.Sprintf("attribute_exists(%s)", attrRef))
		case "not_exists":
			clauses = append(clauses, fmt.Sprintf("attribute_not_exists(%s)", attrRef))
		case "=", "<>", "<", "<=", ">", ">=":
			if f.Type != "NULL" && f.Value == "" {
				return "", fmt.Errorf("filter condition for %q (%s) requires a value", attr, f.Op)
			}
			vKey := fmt.Sprintf(":fltVal%d", idx)
			values[vKey] = attrFromFilter(f.Value, f.Type)
			clauses = append(clauses, fmt.Sprintf("%s %s %s", attrRef, f.Op, vKey))
		case "between":
			if f.Value == "" || f.Value2 == "" {
				return "", fmt.Errorf("between filter for %q requires two values", attr)
			}
			v1 := fmt.Sprintf(":fltVal%da", idx)
			v2 := fmt.Sprintf(":fltVal%db", idx)
			values[v1] = attrFromFilter(f.Value, f.Type)
			values[v2] = attrFromFilter(f.Value2, f.Type)
			clauses = append(clauses, fmt.Sprintf("%s BETWEEN %s AND %s", attrRef, v1, v2))
		case "begins_with":
			if f.Value == "" {
				return "", fmt.Errorf("begins_with filter for %q requires a value", attr)
			}
			vKey := fmt.Sprintf(":fltVal%d", idx)
			values[vKey] = attrFromFilter(f.Value, f.Type)
			clauses = append(clauses, fmt.Sprintf("begins_with(%s, %s)", attrRef, vKey))
		case "contains":
			if f.Value == "" {
				return "", fmt.Errorf("contains filter for %q requires a value", attr)
			}
			vKey := fmt.Sprintf(":fltVal%d", idx)
			values[vKey] = attrFromFilter(f.Value, f.Type)
			clauses = append(clauses, fmt.Sprintf("contains(%s, %s)", attrRef, vKey))
		case "not_contains":
			if f.Value == "" {
				return "", fmt.Errorf("not_contains filter for %q requires a value", attr)
			}
			vKey := fmt.Sprintf(":fltVal%d", idx)
			values[vKey] = attrFromFilter(f.Value, f.Type)
			clauses = append(clauses, fmt.Sprintf("NOT contains(%s, %s)", attrRef, vKey))
		default:
			return "", fmt.Errorf("unsupported filter operator %q", f.Op)
		}
	}
	return strings.Join(clauses, " AND "), nil
}

// ScanItems scans a table (or secondary index) with optional filter conditions,
// page size and continuation token.
func (s *Service) ScanItems(connName, table, index string, filters []FilterCondition, limit int32, token string) (ScanResult, error) {
	ctx := context.Background()
	client, err := s.client(ctx, connName)
	if err != nil {
		return ScanResult{}, err
	}
	exclusive, err := decodeToken(token)
	if err != nil {
		return ScanResult{}, err
	}
	names := map[string]string{}
	values := map[string]types.AttributeValue{}
	filterExpr, err := buildFilterExpression(filters, names, values)
	if err != nil {
		return ScanResult{}, err
	}
	input := &dynamodb.ScanInput{
		TableName:         &table,
		IndexName:         strPtrIfSet(index),
		ExclusiveStartKey: exclusive,
	}
	if filterExpr != "" {
		input.FilterExpression = &filterExpr
	}
	if len(names) > 0 {
		input.ExpressionAttributeNames = names
	}
	if len(values) > 0 {
		input.ExpressionAttributeValues = values
	}
	if limit > 0 {
		input.Limit = &limit
	}
	paginator := dynamodb.NewScanPaginator(client, input)
	if !paginator.HasMorePages() {
		return ScanResult{Items: []map[string]any{}}, nil
	}
	page, err := paginator.NextPage(ctx)
	if err != nil {
		return ScanResult{}, err
	}
	res := ScanResult{
		Items:        itemsFromPage(page.Items),
		Count:        page.Count,
		ScannedCount: page.ScannedCount,
	}
	if res.Items == nil {
		res.Items = []map[string]any{}
	}
	if next, err := encodeToken(page.LastEvaluatedKey); err == nil {
		res.NextToken = next
	}
	return res, nil
}

// QueryItems queries by key condition and optional filter conditions.
// skOp is one of =, <, <=, >, >=, begins_with, between ("" disables the sort-key condition).
func (s *Service) QueryItems(connName, table, index, pkName, pkType, pkValue, skName, skType, skOp, skVal1, skVal2 string, filters []FilterCondition, limit int32, token string) (ScanResult, error) {
	ctx := context.Background()
	client, err := s.client(ctx, connName)
	if err != nil {
		return ScanResult{}, err
	}
	if pkName == "" || pkValue == "" {
		return ScanResult{}, fmt.Errorf("partition key name and value are required")
	}
	expr := "#pkName = :pkValue"
	names := map[string]string{"#pkName": pkName}
	values := map[string]types.AttributeValue{":pkValue": attrFromScalar(pkValue, pkType)}
	switch skOp {
	case "=", "<", "<=", ">", ">=":
		if skName == "" || skVal1 == "" {
			return ScanResult{}, fmt.Errorf("sort key condition requires name and value")
		}
		names["#skName"] = skName
		expr += fmt.Sprintf(" AND #skName %s :skVal", skOp)
		values[":skVal"] = attrFromScalar(skVal1, skType)
	case "begins_with":
		if skName == "" || skVal1 == "" {
			return ScanResult{}, fmt.Errorf("begins_with requires name and prefix")
		}
		names["#skName"] = skName
		expr += " AND begins_with(#skName, :skVal)"
		values[":skVal"] = attrFromScalar(skVal1, skType)
	case "between":
		if skName == "" || skVal1 == "" || skVal2 == "" {
			return ScanResult{}, fmt.Errorf("between requires name and two values")
		}
		names["#skName"] = skName
		expr += " AND #skName BETWEEN :skVal1 AND :skVal2"
		values[":skVal1"] = attrFromScalar(skVal1, skType)
		values[":skVal2"] = attrFromScalar(skVal2, skType)
	}
	filterExpr, err := buildFilterExpression(filters, names, values)
	if err != nil {
		return ScanResult{}, err
	}
	input := &dynamodb.QueryInput{
		TableName:                 &table,
		IndexName:                 strPtrIfSet(index),
		KeyConditionExpression:    &expr,
		ExpressionAttributeNames:  names,
		ExpressionAttributeValues: values,
	}
	if filterExpr != "" {
		input.FilterExpression = &filterExpr
	}
	if limit > 0 {
		input.Limit = &limit
	}
	exclusive, err := decodeToken(token)
	if err != nil {
		return ScanResult{}, err
	}
	input.ExclusiveStartKey = exclusive
	paginator := dynamodb.NewQueryPaginator(client, input)
	if !paginator.HasMorePages() {
		return ScanResult{Items: []map[string]any{}}, nil
	}
	page, err := paginator.NextPage(ctx)
	if err != nil {
		return ScanResult{}, err
	}
	res := ScanResult{
		Items:        itemsFromPage(page.Items),
		Count:        page.Count,
		ScannedCount: page.ScannedCount,
	}
	if res.Items == nil {
		res.Items = []map[string]any{}
	}
	if next, err := encodeToken(page.LastEvaluatedKey); err == nil {
		res.NextToken = next
	}
	return res, nil
}

func strPtrIfSet(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func itemsFromPage(items []map[string]types.AttributeValue) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		out = append(out, itemedit.FromTyped(it))
	}
	return out
}

// GetItem fetches one item by key (DynamoDB JSON). Returns an error when absent.
func (s *Service) GetItem(connName, table string, key map[string]any) (map[string]any, error) {
	ctx := context.Background()
	client, err := s.client(ctx, connName)
	if err != nil {
		return nil, err
	}
	k, err := itemedit.ToTyped(key)
	if err != nil {
		return nil, err
	}
	out, err := client.GetItem(ctx, &dynamodb.GetItemInput{TableName: &table, Key: k})
	if err != nil {
		return nil, err
	}
	if len(out.Item) == 0 {
		return nil, fmt.Errorf("item not found")
	}
	return itemedit.FromTyped(out.Item), nil
}

// PutItem writes a full item (DynamoDB JSON).
func (s *Service) PutItem(connName, table string, item map[string]any) error {
	ctx := context.Background()
	client, err := s.client(ctx, connName)
	if err != nil {
		return err
	}
	typed, err := itemedit.ToTyped(item)
	if err != nil {
		return err
	}
	_, err = client.PutItem(ctx, &dynamodb.PutItemInput{TableName: &table, Item: typed})
	return err
}

// UpdateItem applies SET/REMOVE ops to one item.
func (s *Service) UpdateItem(connName, table string, key map[string]any, ops []UpdateOp) error {
	ctx := context.Background()
	client, err := s.client(ctx, connName)
	if err != nil {
		return err
	}
	k, err := itemedit.ToTyped(key)
	if err != nil {
		return err
	}
	var sets, removes []string
	names := map[string]string{}
	values := map[string]types.AttributeValue{}
	i := 0
	for _, op := range ops {
		if op.Name == "" {
			return fmt.Errorf("attribute name cannot be empty")
		}
		nk := fmt.Sprintf("#n%d", i)
		names[nk] = op.Name
		switch op.Op {
		case "SET":
			vk := fmt.Sprintf(":v%d", i)
			v, err := itemedit.ToTyped(map[string]any{"v": op.Value})
			if err != nil {
				return err
			}
			values[vk] = v["v"]
			sets = append(sets, fmt.Sprintf("%s = %s", nk, vk))
		case "REMOVE":
			removes = append(removes, nk)
		default:
			return fmt.Errorf("unsupported op %q", op.Op)
		}
		i++
	}
	if len(sets) == 0 && len(removes) == 0 {
		return fmt.Errorf("no update operations given")
	}
	var expr string
	if len(sets) > 0 {
		expr = "SET " + joinExprs(sets)
	}
	if len(removes) > 0 {
		if expr != "" {
			expr += " "
		}
		expr += "REMOVE " + joinExprs(removes)
	}
	input := &dynamodb.UpdateItemInput{
		TableName:                &table,
		Key:                      k,
		UpdateExpression:         &expr,
		ExpressionAttributeNames: names,
	}
	if len(values) > 0 {
		input.ExpressionAttributeValues = values
	}
	_, err = client.UpdateItem(ctx, input)
	return err
}

func joinExprs(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ", "
		}
		out += p
	}
	return out
}

// DeleteItem removes one item by key (DynamoDB JSON).
func (s *Service) DeleteItem(connName, table string, key map[string]any) error {
	ctx := context.Background()
	client, err := s.client(ctx, connName)
	if err != nil {
		return err
	}
	k, err := itemedit.ToTyped(key)
	if err != nil {
		return err
	}
	_, err = client.DeleteItem(ctx, &dynamodb.DeleteItemInput{TableName: &table, Key: k})
	return err
}

const (
	batchChunkWrite = 25
	batchChunkGet   = 100
	batchMaxRetry   = 5
)

// BatchWriteItems writes/deletes items in chunks of 25, retrying
// UnprocessedItems with exponential backoff. Remaining entries are returned
// (not silently dropped) and progress is emitted per chunk.
func (s *Service) BatchWriteItems(connName, table string, putItems, deleteKeys []map[string]any) (BatchWriteResult, error) {
	ctx := context.Background()
	client, err := s.client(ctx, connName)
	if err != nil {
		return BatchWriteResult{}, err
	}

	// Build the request list: PUT carries the full item, DELETE the key only.
	type writeReq struct {
		typ   string
		item  map[string]any
		typed map[string]types.AttributeValue
	}
	var reqs []writeReq
	for _, it := range putItems {
		typed, err := itemedit.ToTyped(it)
		if err != nil {
			return BatchWriteResult{}, fmt.Errorf("put item: %w", err)
		}
		reqs = append(reqs, writeReq{typ: "PUT", item: it, typed: typed})
	}
	for _, k := range deleteKeys {
		typed, err := itemedit.ToTyped(k)
		if err != nil {
			return BatchWriteResult{}, fmt.Errorf("delete key: %w", err)
		}
		reqs = append(reqs, writeReq{typ: "DELETE", item: k, typed: typed})
	}

	res := BatchWriteResult{Requested: len(reqs)}
	total := len(reqs)
	done := 0

	for start := 0; start < len(reqs); start += batchChunkWrite {
		end := start + batchChunkWrite
		if end > len(reqs) {
			end = len(reqs)
		}
		chunk := reqs[start:end]
		pending := chunk
		var lastErr error
		for attempt := 0; attempt < batchMaxRetry && len(pending) > 0; attempt++ {
			if attempt > 0 {
				time.Sleep(time.Duration(100*(1<<attempt)) * time.Millisecond)
			}
			requests := make([]types.WriteRequest, 0, len(pending))
			for _, r := range pending {
				if r.typ == "PUT" {
					requests = append(requests, types.WriteRequest{
						PutRequest: &types.PutRequest{Item: r.typed},
					})
				} else {
					requests = append(requests, types.WriteRequest{
						DeleteRequest: &types.DeleteRequest{Key: r.typed},
					})
				}
			}
			out, err := client.BatchWriteItem(ctx, &dynamodb.BatchWriteItemInput{
				RequestItems: map[string][]types.WriteRequest{table: requests},
			})
			if err != nil {
				lastErr = err
				break
			}
			// Figure out which entries remain unprocessed by re-sending only
			// those whose item is present in UnprocessedItems.
			unprocessedItem := out.UnprocessedItems[table]
			if len(unprocessedItem) == 0 {
				pending = nil
				break
			}
			// Match by serialising each unprocessed key back to wire JSON.
			upJSON := make(map[string]bool, len(unprocessedItem))
			for _, u := range unprocessedItem {
				var wire map[string]any
				if u.PutRequest != nil {
					wire = itemedit.FromTyped(u.PutRequest.Item)
				} else if u.DeleteRequest != nil {
					wire = itemedit.FromTyped(u.DeleteRequest.Key)
				}
				b, _ := json.Marshal(wire)
				upJSON[string(b)] = true
			}
			var still []writeReq
			for _, r := range pending {
				b, _ := json.Marshal(r.item)
				if upJSON[string(b)] {
					still = append(still, r)
				} else {
					done++
				}
			}
			pending = still
		}
		if lastErr != nil {
			res.Errors = append(res.Errors, lastErr.Error())
			for _, r := range pending {
				// a failed chunk touches nothing, so its entries stay pending
				res.Unprocessed = append(res.Unprocessed, UnprocessedWrite{Type: r.typ, Item: r.item})
			}
			emit(BatchProgress{Phase: "write", Done: done, Total: total, Err: lastErr.Error()})
			continue // skip to next chunk, entries here count as unprocessed
		}
		for _, r := range pending {
			res.Unprocessed = append(res.Unprocessed, UnprocessedWrite{Type: r.typ, Item: r.item})
		}
		emit(BatchProgress{Phase: "write", Done: done, Total: total})
	}

	res.Processed = res.Requested - len(res.Unprocessed)
	return res, nil
}

// BatchGetItems fetches items by primary key in chunks of 100 with retry.
func (s *Service) BatchGetItems(connName, table string, keys []map[string]any) (BatchGetResult, error) {
	ctx := context.Background()
	client, err := s.client(ctx, connName)
	if err != nil {
		return BatchGetResult{}, err
	}
	type typedKey struct {
		raw   map[string]any
		typed map[string]types.AttributeValue
	}
	var all []typedKey
	for _, k := range keys {
		typed, err := itemedit.ToTyped(k)
		if err != nil {
			return BatchGetResult{}, fmt.Errorf("key: %w", err)
		}
		all = append(all, typedKey{raw: k, typed: typed})
	}

	res := BatchGetResult{}
	done := 0
	for start := 0; start < len(all); start += batchChunkGet {
		end := start + batchChunkGet
		if end > len(all) {
			end = len(all)
		}
		pending := all[start:end]
		for attempt := 0; attempt < batchMaxRetry && len(pending) > 0; attempt++ {
			if attempt > 0 {
				time.Sleep(time.Duration(100*(1<<attempt)) * time.Millisecond)
			}
			ks := make([]map[string]types.AttributeValue, 0, len(pending))
			for _, k := range pending {
				ks = append(ks, k.typed)
			}
			out, err := client.BatchGetItem(ctx, &dynamodb.BatchGetItemInput{
				RequestItems: map[string]types.KeysAndAttributes{
					table: {Keys: ks},
				},
			})
			if err != nil {
				res.Errors = append(res.Errors, err.Error())
				pending = nil
				break
			}
			for _, it := range out.Responses[table] {
				res.Items = append(res.Items, itemedit.FromTyped(it))
			}
			up := out.UnprocessedKeys[table].Keys
			if len(up) == 0 {
				done += len(pending)
				pending = nil
				break
			}
			upJSON := make(map[string]bool, len(up))
			for _, u := range up {
				b, _ := json.Marshal(itemedit.FromTyped(u))
				upJSON[string(b)] = true
			}
			var still []typedKey
			for _, k := range pending {
				b, _ := json.Marshal(k.raw)
				if upJSON[string(b)] {
					still = append(still, k)
				} else {
					done++
				}
			}
			pending = still
		}
		for _, k := range pending {
			res.MissingKeys = append(res.MissingKeys, k.raw)
		}
		emit(BatchProgress{Phase: "get", Done: done, Total: len(all)})
	}

	// Report keys that were processed but matched no stored item as missing.
	// A requested key matches a returned item when every key attribute exists
	// in the item with an equal value.
	type attrSet map[string]string // attr name -> canonical JSON of the attribute
	keySet := func(m map[string]any) attrSet {
		s := attrSet{}
		for name, v := range m {
			b, _ := json.Marshal(v)
			s[name] = string(b)
		}
		return s
	}
	returned := make([]attrSet, 0, len(res.Items))
	for _, it := range res.Items {
		returned = append(returned, keySet(it))
	}
	res.MissingKeys = nil
	for _, k := range all {
		req := keySet(k.raw)
		found := false
		for _, r := range returned {
			match := len(req) <= len(r)
			for name, v := range req {
				if r[name] != v {
					match = false
					break
				}
			}
			if match {
				found = true
				break
			}
		}
		if !found {
			res.MissingKeys = append(res.MissingKeys, k.raw)
		}
	}
	return res, nil
}
