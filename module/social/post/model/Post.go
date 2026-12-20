package model

import (
	"time"

	authModel "Road-To-Destination-BE/module/authentication/model"
	tripModel "Road-To-Destination-BE/module/trip/model"
	"Road-To-Destination-BE/utils"
	"Road-To-Destination-BE/utils/enum"

	"github.com/google/uuid"
)

// Post is ordinary social content with optional catalog and trip attachments.
// Media stays in the shared media domain; services enforce text/media/trip nonemptiness.
type Post struct {
	utils.Base
	Type              enum.PostType             `json:"type" gorm:"type:varchar(16);not null;check:chk_post_type,type IN ('normal','recruitment','trip')" swaggertype:"string"`
	RecruitmentType   *enum.PostRecruitmentType `json:"recruitmentType,omitempty" gorm:"type:varchar(16);check:chk_post_recruitment_type,recruitment_type IS NULL OR recruitment_type IN ('driver','passenger','group')" swaggertype:"string"`
	TripDisplayFields []enum.TripDisplayField   `json:"tripDisplayFields" gorm:"serializer:json;type:jsonb;not null;default:'[]'" swaggertype:"array,string"`
	ArchivedAt        *time.Time                `json:"archivedAt,omitempty"`

	AuthorID *uuid.UUID        `json:"authorId,omitempty" gorm:"type:uuid;index;uniqueIndex:idx_post_client,priority:1"`
	Author   *authModel.User   `json:"-" gorm:"foreignKey:AuthorID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL;"`
	Audience enum.PostAudience `json:"audience" gorm:"type:varchar(16);not null;check:chk_post_audience,audience IN ('authenticated','followers','private')" swaggertype:"string"`
	Body     string            `json:"body" gorm:"type:text;not null;default:'';check:chk_post_body,char_length(body) <= 5000 AND (deleted_at IS NULL OR body = '')"`
	// A DTO must authorize trip details before exposing an attachment ID or card.
	TripID *uuid.UUID      `json:"-" gorm:"type:uuid;index;check:chk_post_trip_attachment,trip_id IS NULL OR has_trip_attachment"`
	Trip   *tripModel.Trip `json:"-" gorm:"foreignKey:TripID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL;"`
	// This survives SET NULL on trip deletion, retaining an unavailable attachment.
	HasTripAttachment bool                `json:"-" gorm:"not null;default:false"`
	LocationID        *uuid.UUID          `json:"locationId,omitempty" gorm:"type:uuid;index"`
	Location          *tripModel.Location `json:"-" gorm:"foreignKey:LocationID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL;"`
	ClientOperationID uuid.UUID           `json:"-" gorm:"type:uuid;not null;uniqueIndex:idx_post_client,priority:2"`
	RequestHash       string              `json:"-" gorm:"type:varchar(64);not null;check:chk_post_request_hash,char_length(request_hash) = 64"`
	Revision          int64               `json:"revision" gorm:"not null;default:1;check:chk_post_revision,revision > 0"`
	EditedAt          *time.Time          `json:"editedAt,omitempty"`
	// Keep retry identity on tombstones; explicit queries decide visibility.
	DeletedAt *time.Time `json:"deletedAt,omitempty"`
}

func (Post) TableName() string { return "posts" }
