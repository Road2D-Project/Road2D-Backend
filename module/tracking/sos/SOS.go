// Package sos implements durable trip SOS commands and their realtime delivery.
package sos

import (
	"context"

	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/share/outbox"
	"Road-To-Destination-BE/module/tracking/sos/controller"
	"Road-To-Destination-BE/module/tracking/sos/model"
	"Road-To-Destination-BE/module/tracking/sos/repository"
	"Road-To-Destination-BE/module/tracking/sos/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Module struct {
	controller *controller.SOSController
	records    *repository.SOSRepository
	delivery   *Delivery
}

func NewSOSModule(db *gorm.DB, auth *middleware.AuthenticationMiddleware, limiter controller.WriteLimiter, rooms RoomPublisher, policy service.Policy) *Module {
	records := repository.NewSOSRepository(db)
	signals := service.NewSOSService(records.Transaction, records, policy)
	return &Module{controller: controller.NewSOSController(signals, auth, limiter), records: records, delivery: NewDelivery(rooms, records)}
}

func (m *Module) RegisterRoutes(router *gin.RouterGroup) { m.controller.RegisterRoutes(router) }
func (m *Module) Handle(ctx context.Context, event outbox.Event) error {
	return m.delivery.Handle(ctx, event)
}
func (m *Module) LoadStates(ctx context.Context, trip uuid.UUID) ([]model.SOS, error) {
	return m.records.LoadStates(ctx, trip)
}
