package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/conversation/model/response"
	"Road-To-Destination-BE/module/conversation/repository"
	"Road-To-Destination-BE/module/conversation/service"
	"Road-To-Destination-BE/module/share"
	"context"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var _ share.RouterRegistrar = (*ChatController)(nil)

var (
	_ = response.ConversationListResponse{}
	_ = response.ConversationResponse{}
	_ = response.MessageListResponse{}
	_ = response.MessageResponse{}
	_ = response.EventListResponse{}
	_ = response.ReplayRequiredResponse{}
	_ = response.ConversationLinksListResponse{}
)

type ChatController struct {
	avatars     *userview.AvatarResolver
	reads       *service.ConversationService
	messages    *service.MessageService
	state       *service.ConversationStateService
	media       *service.ConversationMediaService
	links       *service.ConversationLinksService
	events      *service.EventReplayService
	auth        *middleware.AuthenticationMiddleware
	sendLimiter MessageSendLimiter
	newAssets   func(*gorm.DB) service.MessageAssets
	db          *gorm.DB
}

func (ctrl *ChatController) WithMessageAssets(factory func(*gorm.DB) service.MessageAssets) *ChatController {
	ctrl.newAssets = factory
	ctrl.reads.WithMessageAssets(factory(ctrl.db))
	return ctrl
}

type MessageSendLimiter interface{ RequireLimiter() gin.HandlerFunc }

func (ctrl *ChatController) WithConversationMedia(reader service.ConversationMediaReader) *ChatController {
	ctrl.media = service.NewConversationMediaService(reader)
	return ctrl
}

func (ctrl *ChatController) WithPollCards(reader service.PollCardReader) *ChatController {
	ctrl.reads.WithPollCards(reader)
	return ctrl
}

func NewChatController(db *gorm.DB, auth *middleware.AuthenticationMiddleware, sendLimiter MessageSendLimiter) *ChatController {
	reads := repository.NewConversationRepository(db)
	mutations := repository.NewMutationRepository(db)
	ctrl := &ChatController{db: db}
	transaction := func(ctx context.Context, actor, id uuid.UUID, run func(service.ChatWrite) error) error {
		return mutations.Transaction(ctx, actor, id, func(tx *repository.MutationRepository) error {
			write := service.ChatWrite{Conversation: tx.Conversation, Member: tx.Member, Now: tx.Now, Messages: tx, State: tx, Events: tx, Info: tx}
			if ctrl.newAssets != nil {
				write.Assets = ctrl.newAssets(tx.TransactionDB())
			}
			return run(write)
		})
	}
	ctrl.reads, ctrl.messages = service.NewConversationService(reads), service.NewMessageService(transaction)
	ctrl.links = service.NewConversationLinksService(reads)
	ctrl.state, ctrl.events, ctrl.auth, ctrl.sendLimiter = service.NewConversationStateService(transaction), service.NewEventReplayService(reads), auth, sendLimiter
	return ctrl
}

func (ctrl *ChatController) RegisterRoutes(router *gin.RouterGroup) {
	chat := router.Group("/conversations", ctrl.auth.RequireAuth())
	chat.GET("", ctrl.HandleListConversations())
	chat.GET("/:conversationId", ctrl.HandleGetConversation())
	chat.PATCH("/:conversationId", ctrl.HandleUpdateConversation())
	chat.GET("/:conversationId/media", ctrl.HandleListConversationMedia())
	chat.GET("/:conversationId/links", ctrl.HandleListConversationLinks())
	chat.GET("/:conversationId/messages", ctrl.HandleListMessages())
	if ctrl.sendLimiter != nil {
		chat.POST("/:conversationId/messages", ctrl.sendLimiter.RequireLimiter(), ctrl.HandleCreateMessage())
	} else {
		chat.POST("/:conversationId/messages", ctrl.HandleCreateMessage())
	}
	chat.PATCH("/:conversationId/messages/:messageId", ctrl.HandleUpdateMessage())
	chat.DELETE("/:conversationId/messages/:messageId", ctrl.HandleDeleteMessage())
	chat.PUT("/:conversationId/read", ctrl.HandleMarkRead())
	chat.PATCH("/:conversationId/preferences", ctrl.HandleUpdatePreferences())
	chat.GET("/:conversationId/events", ctrl.HandleListEvents())
}

// Assert transaction-bound adapters satisfy only the capabilities consumers use.
var (
	_ service.MessageStore              = (*repository.MutationRepository)(nil)
	_ service.UserStateStore            = (*repository.MutationRepository)(nil)
	_ service.ConversationEventAppender = (*repository.MutationRepository)(nil)
	_ service.ConversationInfoStore     = (*repository.MutationRepository)(nil)
	_ service.ConversationMediaReader   = (*repository.MessageAssetRepository)(nil)
	_ service.ConversationLinksReader   = (*repository.ConversationRepository)(nil)
)
