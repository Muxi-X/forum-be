package service

import (
	"context"
	pb "forum-post/proto"
	logger "forum/log"
	"forum/pkg/errno"
)

// ListCollection
// todo 后续需要修改成通用的 ListCollection 接口，支持不同类型的收藏
func (s *PostService) ListCollection(ctx context.Context, req *pb.ListPostPartInfoRequest, resp *pb.ListPostPartInfoResponse) error {
	logger.Info("PostService ListCollections")

	domains, err := s.userListDomains(ctx, req.GetUserId())
	if err != nil {
		return err
	}

	postIds, err := s.Dao.ListCollectionPostIDsByUser(req.TargetUserId, domains, req.Offset, req.Limit, req.LastId, req.Pagination)
	if err != nil {
		return errno.ServerErr(errno.ErrDatabase, err.Error())
	}

	posts, err := s.Dao.ListPostInfoByPostIds(postIds, domains, 0, 0, 0, false)
	if err != nil {
		return errno.ServerErr(errno.ErrListPostInfoByPostIds, err.Error())
	}

	resp.Posts = posts

	return nil
}
