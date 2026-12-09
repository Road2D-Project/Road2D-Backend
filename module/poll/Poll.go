// Package poll implements text-only, single-choice polls in trip conversations.
package poll

import (
	"Road-To-Destination-BE/middleware"
	conversationAccess "Road-To-Destination-BE/module/conversation/access"
	"Road-To-Destination-BE/module/poll/controller"
	"Road-To-Destination-BE/module/poll/integration"
	"Road-To-Destination-BE/module/poll/model/response"
	"Road-To-Destination-BE/module/poll/repository"
	"Road-To-Destination-BE/module/poll/service"
	"Road-To-Destination-BE/module/poll/worker"
	"context"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Module struct {
	controller *controller.PollController
	records    *repository.PollRepository
	deadlines  *worker.DeadlineWorker
}

func NewPollModule(db *gorm.DB, auth *middleware.AuthenticationMiddleware, limiter controller.WriteLimiter) *Module {
	factory := func(tx *gorm.DB) service.ConversationContext {
		return integration.NewConversationAdapter(conversationAccess.NewPollContext(tx))
	}
	records := repository.NewPollRepository(db, factory)
	polls := service.NewPollService(records.Transaction, records)
	return &Module{controller.NewPollController(polls, auth, limiter), records, worker.NewDeadlineWorker(records, polls)}
}
func (m *Module) RegisterRoutes(router *gin.RouterGroup) { m.controller.RegisterRoutes(router) }
func (m *Module) RunDeadlines(ctx context.Context)       { m.deadlines.Run(ctx) }
func (m *Module) ReadPollCards(ctx context.Context, actor, conversation uuid.UUID, messages []uuid.UUID) (map[uuid.UUID]response.PollResponse, error) {
	return m.records.ReadPollCards(ctx, actor, conversation, messages)
}
