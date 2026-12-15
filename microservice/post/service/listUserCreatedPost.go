package service

import (
	"context"
	pb "forum-post/proto"
	logger "forum/log"
	"forum/pkg/errno"
)

func (s *PostService) ListUserCreatedPost(ctx context.Context, req *pb.ListPostPartInfoRequest, resp *pb.ListPostPartInfoResponse) error {
	logger.Info("PostService ListUserCreatedPost")

	targetUserId := req.GetTargetUserId()
	if targetUserId == 0 {
		targetUserId = req.GetUserId()
	}
	domains, err := s.userListDomains(ctx, req.GetUserId())
	if err != nil {
		return err
	}

	postIds, err := s.Dao.ListUserCreatedPost(targetUserId, domains, req.Offset, req.Limit, req.LastId, req.Pagination)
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
