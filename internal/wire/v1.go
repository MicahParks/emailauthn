package wire

import (
	"encoding/json"
	"time"

	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func Time(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

func Struct(raw []byte) *structpb.Struct {
	fields := map[string]any{}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return &structpb.Struct{}
	}
	out, err := structpb.NewStruct(fields)
	if err != nil {
		return &structpb.Struct{}
	}
	return out
}

func StructJSON(s *structpb.Struct) []byte {
	if s == nil {
		return []byte("{}")
	}
	raw, err := json.Marshal(s.AsMap())
	if err != nil {
		return []byte("{}")
	}
	return raw
}
