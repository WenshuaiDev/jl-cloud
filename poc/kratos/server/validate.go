package main

import (
	"fmt"

	"google.golang.org/protobuf/proto"
	"buf.build/go/protovalidate"
)

var validator = func() protovalidate.Validator {
	v, err := protovalidate.New()
	if err != nil {
		panic(err)
	}
	return v
}()

func protovalidateValidate(req any) error {
	msg, ok := req.(proto.Message)
	if !ok {
		return nil
	}
	if err := validator.Validate(msg); err != nil {
		return fmt.Errorf("%s", firstLine(err.Error()))
	}
	return nil
}

func firstLine(s string) string {
	for i, c := range s {
		if c == '\n' {
			return s[:i]
		}
	}
	if len(s) > 200 {
		return s[:200]
	}
	return s
}
