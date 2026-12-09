package bench

import (
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "poc-kratos/api/iot/v1"
)

func samplePoint() *v1.TelemetryPoint {
	return &v1.TelemetryPoint{
		DeviceId:   "dev-001",
		ChannelId:  "ch01",
		EventTime:  timestamppb.New(time.Now()),
		IngestTime: timestamppb.New(time.Now()),
		Value:      &v1.ChannelValue{Kind: &v1.ChannelValue_DoubleValue{DoubleValue: 20.5}},
	}
}

func BenchmarkProtojsonMarshal(b *testing.B) {
	p := samplePoint()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, _ := protojson.Marshal(p)
		_ = out
	}
}

func BenchmarkProtojsonUnmarshal(b *testing.B) {
	p := samplePoint()
	data, _ := protojson.Marshal(p)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m := &v1.TelemetryPoint{}
		_ = protojson.Unmarshal(data, m)
	}
}

// 对比：批量遥测响应（典型的查询返回体）
func BenchmarkProtojsonMarshalBatch100(b *testing.B) {
	pts := make([]*v1.TelemetryPoint, 100)
	for i := range pts {
		pts[i] = samplePoint()
	}
	resp := &v1.QueryTelemetryResponse{Points: pts}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, _ := protojson.Marshal(resp)
		_ = out
	}
}
