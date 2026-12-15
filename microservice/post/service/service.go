package service

import (
	"context"
	"forum-post/dao"
	pb "forum-post/proto"
	"forum-user/pkg/role"
	pbu "forum-user/proto"
	"forum/client"
	logger "forum/log"
	"forum/pkg/constvar"
	"forum/pkg/errno"
	"sync"
	"time"

	_ "github.com/go-micro/plugins/v4/registry/kubernetes"
	mclient "go-micro.dev/v4/client"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const userProfileRPCTimeout = 60 * time.Second

// PostService ... 帖子服务
type PostService struct {
	Dao dao.Interface
}

func New(i dao.Interface) *PostService {
	service := new(PostService)
	service.Dao = i
	return service
}

func (s *PostService) processComments(userId uint32, commentInfos []*dao.CommentInfo) []*pb.CommentInfo {
	comments := make([]*pb.CommentInfo, len(commentInfos))
	var wg sync.WaitGroup
	var mu sync.Mutex
	ch := make(chan struct{}, 10)

	for i, comment := range commentInfos {

		wg.Add(1)

		go func(i int, comment *dao.CommentInfo) {
			ch <- struct{}{}
			defer func() {
				<-ch
				wg.Done()
			}()

			item := dao.Item{
				Id:       comment.Id,
				TypeName: constvar.Comment,
			}

			num, err := s.Dao.GetLikedNum(item)
			if err != nil {
				logger.Error(errno.ErrRedis.Error(), logger.String(err.Error()))
			}

			isLiked, err := s.Dao.IsUserHadLike(userId, item)
			if err != nil {
				logger.Error(errno.ErrRedis.Error(), logger.String(err.Error()))
			}

			commentInfo := &pb.CommentInfo{
				Id:            comment.Id,
				TypeName:      comment.TypeName,
				Content:       comment.Content,
				FatherId:      comment.FatherId,
				CreateTime:    timestamppb.New(comment.CreatedAt),
				CreatorId:     comment.CreatorId,
				CreatorName:   comment.CreatorName,
				CreatorAvatar: comment.CreatorAvatar,
				LikeNum:       uint32(num),
				IsLiked:       isLiked,
				ImgUrl:        comment.ImgUrl,
			}

			mu.Lock()
			comments[i] = commentInfo
			mu.Unlock()
		}(i, comment)
	}

	wg.Wait()
	return comments
}

func (s *PostService) getPostInfo(postId uint32, userId uint32) (bool, bool, uint32, []string, uint32, uint32) {
	item := dao.Item{
		Id:       postId,
		TypeName: constvar.Post,
	}

	isLiked, err := s.Dao.IsUserHadLike(userId, item)
	if err != nil {
		logger.Error(errno.ErrRedis.Error(), logger.String(err.Error()))
	}

	isCollection, err := s.Dao.IsUserCollected(userId, constvar.CollectionPost, postId)
	if err != nil {
		logger.Error(errno.ErrDatabase.Error(), logger.String(err.Error()))
	}

	likeNum, err := s.Dao.GetLikedNum(item)
	if err != nil {
		logger.Error(errno.ErrRedis.Error(), logger.String(err.Error()))
	}

	tags, _, err := s.Dao.ListTagsByPostId(postId)
	if err != nil {
		logger.Error(errno.ErrDatabase.Error(), logger.String(err.Error()))
	}

	commentNum, err := s.Dao.GetCommentNumByPostId(postId)
	if err != nil {
		logger.Error(errno.ErrDatabase.Error(), logger.String(err.Error()))
	}

	collectionNum, err := s.Dao.GetCollectionNum(constvar.CollectionPost, postId)
	if err != nil {
		logger.Error(errno.ErrDatabase.Error(), logger.String(err.Error()))
	}

	return isLiked, isCollection, uint32(likeNum), tags, commentNum, collectionNum
}

func (s *PostService) GetUserDomain(ctx context.Context, userId uint32) (string, error) {
	getResp, err := client.UserClient.GetProfile(
		ctx,
		&pbu.GetRequest{Id: userId},
		mclient.WithRequestTimeout(userProfileRPCTimeout),
		withUserProfileConnectionTimeout(15*time.Second),
	)
	if err != nil {
		return "", err
	}

	return role.Role2Domain(getResp.GetRole()), nil
}

// 用户主页的内容可见范围只取决于访问者，不能借用主页主人的权限。
func (s *PostService) userListDomains(ctx context.Context, viewerID uint32) ([]string, error) {
	if viewerID == 0 {
		return nil, errno.ServerErr(errno.ErrPermissionDenied, "viewer required")
	}
	domain, err := s.GetUserDomain(ctx, viewerID)
	if err != nil {
		return nil, errno.ServerErr(errno.ErrRPC, err.Error())
	}
	switch domain {
	case constvar.NormalDomain:
		return []string{constvar.NormalDomain}, nil
	case constvar.MuxiDomain:
		return []string{constvar.NormalDomain, constvar.MuxiDomain}, nil
	default:
		return nil, errno.ServerErr(errno.ErrPermissionDenied, "unknown viewer domain")
	}
}

func withUserProfileConnectionTimeout(d time.Duration) mclient.CallOption {
	return func(o *mclient.CallOptions) {
		o.ConnectionTimeout = d
	}
}

func (s *PostService) CreateMessage(ctx context.Context, userId uint32, message string) {
	go func() {
		req := &pbu.CreateMessageRequest{
			Message: message,
			UserId:  userId,
		}

		_, err := client.UserClient.CreateMessage(ctx, req)
		if err != nil {
			logger.Error(errno.ErrRPC.Error(), logger.String(err.Error()))
		}
	}()
}
