package service

import (
	"context"
	"errors"
	"forum-post/dao"
	pb "forum-post/proto"
	pbu "forum-user/proto"
	"forum/client"
	"forum/pkg/constvar"
	"slices"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/go-redis/redis"
	mclient "go-micro.dev/v4/client"
	"gorm.io/gorm"
)

type visibilityUserClient struct {
	pbu.UserService
	role string
}

func (c visibilityUserClient) GetProfile(_ context.Context, req *pbu.GetRequest, _ ...mclient.CallOption) (*pbu.UserProfile, error) {
	if req.Id == 9 {
		return &pbu.UserProfile{Role: constvar.MuxiRole}, nil
	}
	if req.Id != 1 || c.role == "unavailable" {
		return nil, errors.New("profile unavailable")
	}
	return &pbu.UserProfile{Role: c.role}, nil
}

func TestUserListVisibility(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&dao.PostModel{}, &dao.CollectionModel{}, &dao.CommentModel{}, &dao.Post2TagModel{}); err != nil {
		t.Fatal(err)
	}
	// 主页主人为 9，访问者为 1。内部内容排在公开内容之前。
	for _, stmt := range []string{
		"CREATE TABLE users (id INTEGER, name TEXT, avatar TEXT)",
		"INSERT INTO users VALUES (9, 'creator', '')",
		"INSERT INTO posts (id, creator_id, domain, re) VALUES (1, 9, 'normal', 0), (2, 9, 'muxi', 0)",
		`CREATE TABLE sip_scores (id INTEGER, creator_id INTEGER, domain TEXT, deleted_at INTEGER,
			created_at DATETIME, updated_at DATETIME, last_modified_by INTEGER, entry_count INTEGER,
			collect_count INTEGER, participant_count INTEGER, is_report INTEGER, name TEXT,
			description TEXT, cover_img TEXT, category TEXT)`,
		"INSERT INTO sip_scores (id, creator_id, domain, deleted_at) VALUES (1, 9, 'normal', 0), (2, 9, 'muxi', 0)",
		"CREATE TABLE sip_score_entries (id INTEGER, sip_score_id INTEGER, participant_count INTEGER, updated_at DATETIME, deleted_at INTEGER)",
		"INSERT INTO collections (user_id, content_type, content_id, deleted_at) VALUES (9, 1, 1, 0), (9, 1, 2, 0), (9, 2, 1, 0), (9, 2, 2, 0)",
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	cache := redis.NewClient(&redis.Options{})
	defer cache.Close()
	cache.WrapProcess(func(_ func(redis.Cmder) error) func(redis.Cmder) error {
		return func(cmd redis.Cmder) error {
			switch cmd.Name() {
			case "smembers":
				*cmd.(*redis.StringSliceCmd) = *redis.NewStringSliceResult([]string{"post:2", "post:1"}, nil)
			case "scard":
				*cmd.(*redis.IntCmd) = *redis.NewIntResult(0, nil)
			default:
				t.Fatalf("unexpected Redis command %s", cmd.Name())
			}
			return nil
		}
	})

	original := client.UserClient
	t.Cleanup(func() { client.UserClient = original })
	s := New(&dao.Dao{DB: db, Redis: cache})
	for _, tc := range []struct {
		role     string
		viewerID uint32
		limit    uint32
		want     []uint32
	}{
		{constvar.NormalRole, 1, 1, []uint32{1}},
		{constvar.NormalAdminRole, 1, 0, []uint32{1}},
		{constvar.MuxiRole, 1, 2, []uint32{2, 1}},
		{constvar.MuxiAdminRole, 1, 0, []uint32{2, 1}},
		{constvar.SuperAdminRole, 1, 0, []uint32{2, 1}},
		{"unknown", 1, 0, nil},
		{"unavailable", 1, 0, nil},
		{"missing viewer", 0, 0, nil},
	} {
		t.Run(tc.role, func(t *testing.T) {
			client.UserClient = visibilityUserClient{role: tc.role}
			req := &pb.ListPostPartInfoRequest{UserId: tc.viewerID, TargetUserId: 9, Pagination: tc.limit > 0, Limit: tc.limit}
			check := func(name string, ids []uint32, err error) {
				t.Helper()
				if (err != nil) != (tc.want == nil) || !slices.Equal(ids, tc.want) {
					t.Errorf("%s: got %v, err %v, want %v", name, ids, err, tc.want)
				}
			}
			for name, list := range map[string]func(context.Context, *pb.ListPostPartInfoRequest, *pb.ListPostPartInfoResponse) error{
				"created posts":   s.ListUserCreatedPost,
				"collected posts": s.ListCollection,
				"liked posts":     s.ListLikeByUserId,
			} {
				var resp pb.ListPostPartInfoResponse
				err := list(t.Context(), req, &resp)
				var ids []uint32
				for _, post := range resp.Posts {
					ids = append(ids, post.Id)
				}
				check(name, ids, err)
			}
			for name, list := range map[string]func(context.Context, *pb.ListPostPartInfoRequest, *pb.ListSipScoreResponse) error{
				"created scores":   s.ListUserCreatedSipScore,
				"collected scores": s.ListUserCollectedSipScore,
			} {
				var resp pb.ListSipScoreResponse
				err := list(t.Context(), req, &resp)
				var ids []uint32
				for _, score := range resp.SipScores {
					ids = append(ids, score.Meta.Id)
				}
				check(name, ids, err)
			}
		})
	}
}
