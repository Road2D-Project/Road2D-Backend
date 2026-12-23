package service

import (
	"context"
	"time"

	"Road-To-Destination-BE/module/tracking/sos/model"
	"Road-To-Destination-BE/module/tracking/sos/model/request"
	"Road-To-Destination-BE/module/tracking/sos/model/response"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

type SOSStore interface {
	LockMemberTrip(context.Context, uuid.UUID, uuid.UUID) (enum.TripStatus, error)
	FindByOperation(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*model.SOS, error)
	Latest(context.Context, uuid.UUID, uuid.UUID) (*model.SOS, error)
	FindByID(context.Context, uuid.UUID, uuid.UUID) (*model.SOS, error)
	Create(context.Context, *model.SOS) error
	Save(context.Context, *model.SOS) error
	AppendEvent(context.Context, model.SOS) error
}

type Transaction func(context.Context, func(SOSStore) error) error

type SOSHistoryReader interface {
	ListForMember(context.Context, uuid.UUID, uuid.UUID, request.ListSOSRequest, time.Time) ([]model.SOS, error)
}

type SOSService struct {
	transaction Transaction
	history     SOSHistoryReader
	policy      Policy
	now         func() time.Time
}

func NewSOSService(transaction Transaction, history SOSHistoryReader, policy Policy) *SOSService {
	return &SOSService{transaction: transaction, history: history, policy: policy, now: time.Now}
}

func running(status enum.TripStatus) bool {
	return status == enum.TripActive || status == enum.TripStay
}

func (s *SOSService) List(ctx context.Context, actor, trip uuid.UUID, query request.ListSOSRequest) (*response.SOSListResponse, error) {
	if actor == uuid.Nil {
		return nil, ErrForbidden
	}
	if query.Limit == 0 {
		query.Limit = 50
	}
	if query.Limit < 1 || query.Limit > 100 || query.Offset < 0 || query.Offset > 10000 {
		return nil, ErrInvalidInput
	}
	switch query.Status {
	case "", model.StatusActive, model.StatusExpired, model.StatusResolved, model.StatusReplaced:
	default:
		return nil, ErrInvalidInput
	}
	now := s.now().UTC()
	rows, err := s.history.ListForMember(ctx, actor, trip, query, now)
	if err != nil {
		return nil, err
	}
	items := make([]response.SOSResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, response.FromSOS(row, now))
	}
	return &response.SOSListResponse{Items: items, Limit: query.Limit, Offset: query.Offset}, nil
}
