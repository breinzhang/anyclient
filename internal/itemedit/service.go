package itemedit

// Service is the Wails service exposing the converters to the frontend.
type Service struct{}

// ParseDynamo validates DynamoDB JSON text and returns the canonical item.
func (s *Service) ParseDynamo(text string) (map[string]any, error) {
	return ParseDynamoItem([]byte(text))
}

// ToPlainText renders a DynamoDB JSON item as pretty plain JSON.
func (s *Service) ToPlainText(dynamo map[string]any) (string, error) {
	b, err := DynamoToPlainText(dynamo)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// FromPlainText converts plain JSON text into a DynamoDB JSON item.
func (s *Service) FromPlainText(plain string) (map[string]any, error) {
	return PlainTextToDynamoItem([]byte(plain))
}

// ToForm converts a DynamoDB JSON item into the form model.
func (s *Service) ToForm(dynamo map[string]any) ([]FormAttr, error) {
	return ToForm(dynamo)
}

// FromForm converts the form model into a DynamoDB JSON item.
func (s *Service) FromForm(attrs []FormAttr) (map[string]any, error) {
	return FormToDynamo(attrs)
}

// Validate checks an item and its primary key attributes.
func (s *Service) Validate(dynamo map[string]any, hashKey, rangeKey string) error {
	return ValidateItem(dynamo, hashKey, rangeKey)
}

// ParseItemLines parses JSON Lines (plain or DynamoDB JSON per line) for batch import.
func (s *Service) ParseItemLines(text string) ([]map[string]any, error) {
	return ParseItemLines(text)
}
