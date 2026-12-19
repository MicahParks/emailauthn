package dashboard

import (
	"context"
	"fmt"

	"google.golang.org/protobuf/proto"
)

type AccountDeleter interface {
	DeleteOwnAccount(ctx context.Context) error
}

type AdminHandlers struct {
	Accounts AccountDeleter
}

func convert[Out proto.Message](in proto.Message) (Out, error) {
	var zero Out
	raw, err := proto.Marshal(in)
	if err != nil {
		return zero, fmt.Errorf("encode %s: %w", in.ProtoReflect().Descriptor().FullName(), err)
	}
	out := zero.ProtoReflect().New().Interface().(Out)
	if err := (proto.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(raw, out); err != nil {
		return zero, fmt.Errorf("decode %s: %w", out.ProtoReflect().Descriptor().FullName(), err)
	}
	return out, nil
}
