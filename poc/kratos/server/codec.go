package main

import (
	"fmt"

	"github.com/go-kratos/kratos/v3/encoding"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// 平台 canonical JSON codec：以 "json" 名字注册覆盖 v3 默认的标准库 codec。
// POC 关键发现：v3 默认 json codec 是标准库 encoding/json，按 Go struct tag
// （snake_case）解析，camelCase 契约字段会被静默丢弃——必须覆盖。
// 同时默认 protojson codec EmitUnpopulated=true 违反平台 optional 省略契约，
// 因此自定义 MarshalOptions。
func init() {
	encoding.RegisterCodec(canonicalJSONCodec{})
}

var marshalOpts = protojson.MarshalOptions{
	EmitUnpopulated: false, // optional/默认值省略——平台 canonical JSON 契约
	UseProtoNames:   false, // camelCase JSON 名
}
var unmarshalOpts = protojson.UnmarshalOptions{
	DiscardUnknown: true,
}

type canonicalJSONCodec struct{}

func (canonicalJSONCodec) Marshal(v any) ([]byte, error) {
	m, ok := v.(proto.Message)
	if !ok {
		return nil, fmt.Errorf("canonical codec: %T is not proto.Message", v)
	}
	return marshalOpts.Marshal(m)
}

func (canonicalJSONCodec) Unmarshal(data []byte, v any) error {
	if len(data) == 0 {
		return nil
	}
	m, ok := v.(proto.Message)
	if !ok {
		return fmt.Errorf("canonical codec: %T is not proto.Message", v)
	}
	return unmarshalOpts.Unmarshal(data, m)
}

func (canonicalJSONCodec) Name() string { return "json" }
