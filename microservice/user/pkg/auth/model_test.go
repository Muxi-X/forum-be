package auth

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestConcurrentTeamOAuthIsolation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			code := r.FormValue("code")
			fmt.Fprintf(w, `{"data":{"access_token":"access-%s","access_expired":3600,"refresh_token":"refresh-%s","refresh_expired":7200}}`, code, code)
		case "/refresh":
			fmt.Fprintf(w, `{"data":{"access_token":"new-%s","access_expired":3600}}`, r.FormValue("refresh_token"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	oldID, oldSecret := clientID, clientSecret
	oldTokenURL, oldRefreshURL := OauthTokenURL, OauthRefreshURL
	t.Cleanup(func() {
		clientID, clientSecret = oldID, oldSecret
		OauthTokenURL, OauthRefreshURL = oldTokenURL, oldRefreshURL
	})
	clientID, clientSecret = "test-client", "test-secret"
	OauthTokenURL, OauthRefreshURL = server.URL+"/token", server.URL+"/refresh"

	// 等两个请求都完成换码后再读取令牌，确保共享状态时能稳定复现覆盖。
	codes := []string{"alice", "bob"}
	managers := make([]*OauthManagerModel, len(codes))
	var wg sync.WaitGroup
	for i, code := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			managers[i] = NewOAuthManager()
			if err := managers[i].ExchangeAccessTokenWithCode(code); err != nil {
				t.Errorf("exchange %s: %v", code, err)
			}
		}()
	}
	wg.Wait()

	for i, manager := range managers {
		if got, err := manager.GetAccessToken(); err != nil || got != "access-"+codes[i] {
			t.Fatalf("access token for %s: got %q, err %v", codes[i], got, err)
		}
	}

	managers[0].accessExpired = 0
	if got, err := managers[0].GetAccessToken(); err != nil || got != "new-refresh-alice" {
		t.Fatalf("refresh alice: got %q, err %v", got, err)
	}
	if got, err := managers[1].GetAccessToken(); err != nil || got != "access-bob" {
		t.Fatalf("bob after alice refreshed: got %q, err %v", got, err)
	}
}
