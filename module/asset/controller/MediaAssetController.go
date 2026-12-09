package controller

import (
	"Road-To-Destination-BE/middleware"
	"Road-To-Destination-BE/module/asset/service"
	"Road-To-Destination-BE/module/objectStorage"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type MediaAssetController struct {
	storageClient   *objectStorage.Client
	auth            *middleware.AuthenticationMiddleware
	db              *gorm.DB
	attachmentReads service.AttachmentReadAuthorizer
	messageUploads  service.MessageUploadAuthorizer
}

func (m *MediaAssetController) WithMessageUploads(auth service.MessageUploadAuthorizer) *MediaAssetController {
	m.messageUploads = auth
	return m
}

func (m *MediaAssetController) WithAttachmentReads(reads service.AttachmentReadAuthorizer) *MediaAssetController {
	m.attachmentReads = reads
	return m
}

func NewAssetMediaController(storageObject *objectStorage.Client, authenticationMiddleware *middleware.AuthenticationMiddleware, db *gorm.DB) *MediaAssetController {
	return &MediaAssetController{
		storageClient: storageObject,
		auth:          authenticationMiddleware,
		db:            db,
	}
}
func (m *MediaAssetController) RegisterRoutes(router *gin.RouterGroup) {
	media := router.Group("/assets", m.auth.RequireAuth())
	media.POST("/upload", m.HandleUploadAsset())
	media.POST("/:assetsId/confirm", m.HandleConfirm())
	media.GET("/:assetsId", m.HandleGetAsset())
	media.DELETE("/:assetsId", m.HandleDeleteAsset())
}
