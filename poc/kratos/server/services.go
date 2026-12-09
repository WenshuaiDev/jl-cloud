package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "poc-kratos/api/iot/v1"
)

// ---- DeviceService：内存存储 CRUD ----

type deviceStore struct {
	mu sync.RWMutex
	m  map[string]*v1.Device
}

type DeviceService struct {
	store *deviceStore
}

func NewDeviceService() *DeviceService {
	return &DeviceService{store: &deviceStore{m: map[string]*v1.Device{}}}
}

func (s *DeviceService) CreateDevice(ctx context.Context, req *v1.CreateDeviceRequest) (*v1.CreateDeviceResponse, error) {
	// 模拟产品校验：product 不存在返回 404 错误模型
	if req.ProductId == "nonexistent" {
		return nil, v1.ErrorProductNotFound("product %s not found", req.ProductId)
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	id := fmt.Sprintf("dev-%d", time.Now().UnixNano()%100000000)
	d := &v1.Device{
		DeviceId:     id,
		ProductId:    req.ProductId,
		DisplayName:  req.DisplayName,
		Status:       v1.DeviceStatus_DEVICE_STATUS_PENDING,
		CreatedAt:    timestamppb.Now(),
		Attributes:   req.Attributes,
		ChannelCount: 16,
		IdentityHash: []byte{0xde, 0xad, 0xbe, 0xef},
	}
	s.store.m[id] = d
	return &v1.CreateDeviceResponse{Device: d}, nil
}

func (s *DeviceService) GetDevice(ctx context.Context, req *v1.GetDeviceRequest) (*v1.GetDeviceResponse, error) {
	s.store.mu.RLock()
	defer s.store.mu.RUnlock()
	d, ok := s.store.m[req.DeviceId]
	if !ok {
		return nil, v1.ErrorDeviceNotFound("device %s not found", req.DeviceId)
	}
	return &v1.GetDeviceResponse{Device: d}, nil
}

func (s *DeviceService) UpdateDevice(ctx context.Context, req *v1.UpdateDeviceRequest) (*v1.UpdateDeviceResponse, error) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	d, ok := s.store.m[req.DeviceId]
	if !ok {
		return nil, v1.ErrorDeviceNotFound("device %s not found", req.DeviceId)
	}
	if req.Device != nil && req.Device.DisplayName != "" {
		d.DisplayName = req.Device.DisplayName
	}
	return &v1.UpdateDeviceResponse{Device: d}, nil
}

// ---- TelemetryService：查询 + SSE 流 ----

type TelemetryService struct {
}

func NewTelemetryService() *TelemetryService { return &TelemetryService{} }

func (s *TelemetryService) QueryTelemetry(ctx context.Context, req *v1.QueryTelemetryRequest) (*v1.QueryTelemetryResponse, error) {
	// 返回确定性假数据：验证 oneof/int64/quality/timestamp 的 wire 形态
	now := time.Now()
	pts := make([]*v1.TelemetryPoint, 0, 3)
	for i := 0; i < 3; i++ {
		pts = append(pts, &v1.TelemetryPoint{
			DeviceId:  req.DeviceId,
			ChannelId: "ch01",
			EventTime: timestamppb.New(now.Add(-time.Duration(i) * time.Second)),
			IngestTime: timestamppb.New(now.Add(-time.Duration(i)*time.Second + 50*time.Millisecond)),
			Value: &v1.ChannelValue{
				Kind: &v1.ChannelValue_DoubleValue{DoubleValue: 20.5 + float64(i)},
			},
			QualityMask: 0,
		})
	}
	// 一个 int64 值验证 int_value 的 JSON 字符串形态
	pts = append(pts, &v1.TelemetryPoint{
		DeviceId:  req.DeviceId,
		ChannelId: "ch02",
		EventTime: timestamppb.New(now),
		IngestTime: timestamppb.New(now),
		Value: &v1.ChannelValue{
			Kind: &v1.ChannelValue_IntValue{IntValue: 9223372036854775000},
		},
		QualityMask: 128, // RETRANSMITTED bit
	})
	return &v1.QueryTelemetryResponse{
		Points: pts,
		Page:   &v1.CursorResponse{NextCursor: "cursor-abc", HasMore: true},
	}, nil
}

func (s *TelemetryService) StreamTelemetry(req *v1.StreamTelemetryRequest, stream v1.TelemetryService_StreamTelemetryServer) error {
	// 每秒发送一个点，共 30 个；验证 SSE 帧格式、顺序性、断开行为
	for i := 0; i < 30; i++ {
		p := &v1.TelemetryPoint{
			DeviceId:   "dev-live",
			ChannelId:  "ch01",
			EventTime:  timestamppb.Now(),
			IngestTime: timestamppb.Now(),
			Value: &v1.ChannelValue{
				Kind: &v1.ChannelValue_DoubleValue{DoubleValue: 20.0 + float64(i)},
			},
			QualityMask: 0,
		}
		if err := stream.Send(p); err != nil {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
	return nil
}

// ---- CommandService ----

type CommandService struct {
}

func NewCommandService() *CommandService { return &CommandService{} }

func (s *CommandService) SendCommand(ctx context.Context, req *v1.SendCommandRequest) (*v1.SendCommandResponse, error) {
	if req.DeviceId == "offline-device" {
		return nil, v1.ErrorCommandTimeout("device %s offline, command not delivered", req.DeviceId)
	}
	cmd := &v1.Command{
		CommandId: fmt.Sprintf("cmd-%d", time.Now().UnixNano()%100000000),
		DeviceId:  req.DeviceId,
		Params:    req.Params,
		Status:    v1.CommandStatus_COMMAND_STATUS_CREATED,
		CreatedAt: timestamppb.Now(),
		ExpiresAt: timestamppb.New(time.Now().Add(24 * time.Hour)),
	}
	return &v1.SendCommandResponse{Command: cmd}, nil
}

// ---- SubscriptionService ----

type SubscriptionService struct {
}

func NewSubscriptionService() *SubscriptionService { return &SubscriptionService{} }

func (s *SubscriptionService) CreateSubscription(ctx context.Context, req *v1.CreateSubscriptionRequest) (*v1.CreateSubscriptionResponse, error) {
	sub := &v1.Subscription{
		SubscriptionId: fmt.Sprintf("sub-%d", time.Now().UnixNano()%100000000),
		Name:           req.Name,
		DeviceFilter:   req.DeviceFilter,
		Target:         req.Target,
		CreatedAt:      timestamppb.Now(),
	}
	return &v1.CreateSubscriptionResponse{Subscription: sub}, nil
}
