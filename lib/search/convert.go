package search

import (
	"encoding/json"
	"fmt"

	"google.golang.org/protobuf/types/known/structpb"

	searchpb "github.com/teapotovh/teapot/proto/search"
)

func rawToStruct(raw json.RawMessage) (*structpb.Struct, error) {
	if len(raw) == 0 {
		return &structpb.Struct{}, nil
	}

	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, fmt.Errorf("error while decoding JSON: %w", err)
	}

	object, err := structpb.NewStruct(value)
	if err != nil {
		return nil, fmt.Errorf("error while encoding struct: %w", err)
	}

	return object, nil
}

func structToRaw(object *structpb.Struct) (json.RawMessage, error) {
	if object == nil {
		return json.RawMessage(`{}`), nil
	}

	raw, err := json.Marshal(object.AsMap())
	if err != nil {
		return nil, fmt.Errorf("error while encoding JSON: %w", err)
	}

	return raw, nil
}

func toIdentifier(identifier Identifier) *searchpb.Identifier {
	return &searchpb.Identifier{
		Service: searchpb.Service(identifier.Service),
		Id:      identifier.ID,
	}
}
