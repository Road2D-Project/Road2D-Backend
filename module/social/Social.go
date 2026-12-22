// Package social groups publishing, interactions, directed following, and feed queries.
// Each submodule keeps its HTTP, persistence, and service layers separate.
package social

import (
	"Road-To-Destination-BE/middleware"
	assetAccess "Road-To-Destination-BE/module/asset/access"
	authRepository "Road-To-Destination-BE/module/authentication/repository"
	"Road-To-Destination-BE/module/authentication/userview"
	"Road-To-Destination-BE/module/share"
	bookmarkController "Road-To-Destination-BE/module/social/bookmark/controller"
	bookmarkRepository "Road-To-Destination-BE/module/social/bookmark/repository"
	bookmarkService "Road-To-Destination-BE/module/social/bookmark/service"
	commentController "Road-To-Destination-BE/module/social/comment/controller"
	commentRepository "Road-To-Destination-BE/module/social/comment/repository"
	commentService "Road-To-Destination-BE/module/social/comment/service"
	feedController "Road-To-Destination-BE/module/social/feed/controller"
	feedRepository "Road-To-Destination-BE/module/social/feed/repository"
	feedService "Road-To-Destination-BE/module/social/feed/service"
	followController "Road-To-Destination-BE/module/social/follow/controller"
	followRepository "Road-To-Destination-BE/module/social/follow/repository"
	followService "Road-To-Destination-BE/module/social/follow/service"
	common2 "Road-To-Destination-BE/module/social/internal/common"
	"Road-To-Destination-BE/module/social/internal/integration"
	"Road-To-Destination-BE/module/social/internal/persistence"
	postController "Road-To-Destination-BE/module/social/post/controller"
	postRepository "Road-To-Destination-BE/module/social/post/repository"
	postService "Road-To-Destination-BE/module/social/post/service"
	ratingController "Road-To-Destination-BE/module/social/rating/controller"
	ratingRepository "Road-To-Destination-BE/module/social/rating/repository"
	ratingService "Road-To-Destination-BE/module/social/rating/service"
	reactionController "Road-To-Destination-BE/module/social/reaction/controller"
	reactionRepository "Road-To-Destination-BE/module/social/reaction/repository"
	reactionService "Road-To-Destination-BE/module/social/reaction/service"
	tripAccess "Road-To-Destination-BE/module/trip/access"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Module struct{ controllers []share.RouterRegistrar }
type WriteLimiter interface{ RequireLimiter() gin.HandlerFunc }

type AssetURLSigner interface{ integration.AssetURLSigner }
type postReadContext struct {
	persistence.PostContextReader
	persistence.PostAssetReader
}

var _ share.RouterRegistrar = (*Module)(nil)

// NewSocialModule wires the six submodules; the shared cursor codec is stable across
// processes using the same configured access secret. No routes bypass auth.
func NewSocialModule(db *gorm.DB, auth *middleware.AuthenticationMiddleware, secret []byte, limiter WriteLimiter, media AssetURLSigner) (*Module, error) {
	if auth == nil || media == nil {
		return nil, common2.ErrInvalidInput
	}
	codec, err := common2.NewCursorCodec(secret)
	if err != nil {
		return nil, err
	}
	// Factories bind each adapter to the current transaction/snapshot, never
	// the outer database handle. Repositories know only consumer contracts.
	newTripAdapter := func(tx *gorm.DB) *integration.TripAdapter {
		return integration.NewTripAdapter(tripAccess.NewReader(tx))
	}
	newLinks := func(tx *gorm.DB) postService.ContextLinks { return newTripAdapter(tx) }
	newAssets := func(tx *gorm.DB) postRepository.ContentAssetStore {
		return integration.NewAssetAdapter(assetAccess.NewContentAssets(tx), media)
	}
	newContextReader := func(tx *gorm.DB) persistence.PostContextReader {
		return postReadContext{newTripAdapter(tx), postRepository.NewPostAssets(tx, newAssets(tx))}
	}
	avatars := userview.NewAvatarResolver(authRepository.NewUserRepository(db), media)
	posts := postRepository.NewPostRepository(db, newLinks, newContextReader).WithPostAssets(newAssets)
	comments := commentRepository.NewCommentRepository(db).WithCommentAssets(func(tx *gorm.DB) persistence.ContentAssetStore { return newAssets(tx) })
	reactions := reactionRepository.NewReactionRepository(db)
	bookmarks := bookmarkRepository.NewBookmarkRepository(db, newContextReader)
	follows := followRepository.NewFollowRepository(db)
	feeds := feedRepository.NewFeedRepository(db, newContextReader)
	return &Module{controllers: []share.RouterRegistrar{
		ratingController.NewRatingController(ratingService.NewRatingService(ratingRepository.NewRatingRepository(db)), auth, limiter),
		postController.NewPostController(postService.NewPostService(posts.Transaction, posts, codec), auth, limiter).WithUserAvatars(avatars),
		commentController.NewCommentController(commentService.NewCommentService(comments.Transaction, comments, codec), auth, limiter).WithUserAvatars(avatars),
		reactionController.NewReactionController(reactionService.NewReactionService(reactions), auth, limiter),
		bookmarkController.NewBookmarkController(bookmarkService.NewBookmarkService(bookmarks, bookmarks, codec), auth, limiter).WithUserAvatars(avatars),
		followController.NewFollowController(followService.NewFollowService(follows, follows, codec).WithAvatarSigner(media), auth, limiter),
		feedController.NewFeedController(feedService.NewFeedService(feeds, codec), auth).WithUserAvatars(avatars),
	}}, nil
}
func (m *Module) RegisterRoutes(router *gin.RouterGroup) {
	for _, ctrl := range m.controllers {
		ctrl.RegisterRoutes(router)
	}
}
