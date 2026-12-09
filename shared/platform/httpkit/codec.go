// Package httpkit 提供平台级 HTTP 契约组件：canonical JSON codec 与统一错误编码器。
//
// 本包代码经 poc/kratos 验证（见 poc/kratos/RESULTS.md）：
// Kratos v3 默认 application/json codec 是标准库 encoding/json（snake_case struct tag），
// camelCase 契约字段会被静默丢弃；且默认 protojson codec EmitUnpopulated=true 违反
// 平台 optional 省略契约。所有服务必须通过本包统一覆盖，禁止各服务自行处理。
package httpkit

import (
	"fmt"

	"github.com/go-kratos/kratos/v3/encoding"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func init() {
	// 以 "json" 名字覆盖 v3 默认标准库 codec（注册表为 map 覆盖语义）。
	// 本包被 import 即生效，全服务共享同一份 canonical JSON 语义。
	encoding.RegisterCodec(canonicalJSONCodec{})
}

var marshalOpts = protojson.MarshalOptions{
	EmitUnpopulated: false, // optional/默认值省略——平台 canonical JSON 契约
	UseProtoNames:   false, // camelCase JSON 字段名
}
var unmarshalOpts = protojson.UnmarshalOptions{
	DiscardUnknown: true, //  forward 兼容：旧客户端遇到新字段不报错
}

type canonicalJSONCodec struct{}

func (canonicalJSONCodec) Marshal(v any) ([]byte, error) {
	m, ok := v.(proto.Message)
	if !ok {
		return nil, fmt.Errorf("httpkit canonical codec: %T is not proto.Message", v)
	}
	return marshalOpts.Marshal(m)
}

func (canonicalJSONCodec) Unmarshal(data []byte, v any) error {
	if len(data) == 0 {
		return nil
	}
	m, ok := v.(proto.Message)
	if !ok {
		return fmt.Errorf("httpkit canonical codec: %T is not proto.Message", v)
	}
	return unmarshalOpts.Unmarshal(data, m)
}

func (canonicalJSONCodec) Name() string { return "json" }

// MarshalJSON 供非 Kratos 路径（如内部工具、测试）使用同一套 canonical 语义。
func MarshalJSON(m proto.Message) ([]byte, error) {
	return marshalOpts.Marshal(m)
}

// UnmarshalJSON 与 MarshalJSON 配对。
func UnmarshalJSON(data []byte, m proto.Message) error {
	return unmarshalOpts.Unmarshal(data, m)
}
