// Package serverinfo implements the internal operational ServiceInfo contract.
package serverinfo

import (
	"context"
	"runtime"
	"time"

	controlv1 "github.com/WenshuaiDev/jl-cloud/iot-platform/controlapi/gen/go/iot/control/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Service struct {
	controlv1.UnimplementedServiceInfoServiceServer

	name      string
	version   string
	gitCommit string
	startedAt time.Time
}

func New(name, version, gitCommit string, startedAt time.Time) *Service {
	return &Service{name: name, version: version, gitCommit: gitCommit, startedAt: startedAt.UTC()}
}

func (s *Service) GetServiceInfo(context.Context, *controlv1.GetServiceInfoRequest) (*controlv1.GetServiceInfoResponse, error) {
	return &controlv1.GetServiceInfoResponse{
		ServiceName:    s.name,
		ServiceVersion: s.version,
		GitCommit:      s.gitCommit,
		GoVersion:      runtime.Version(),
		StartedAt:      timestamppb.New(s.startedAt),
	}, nil
}
