package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/clients/cache"
	"github.com/nacos-group/nacos-sdk-go/v2/common/constant"
	"github.com/nacos-group/nacos-sdk-go/v2/util"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
	"github.com/spf13/viper"
)

func TestInitLocalWithoutNacos(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv(NACOS_ENV, "")
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("local_name: local-fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Init(path, "FORUM_FIXTURE"); err != nil {
		t.Fatal(err)
	}
	if got := viper.GetString("local_name"); got != "local-fixture" {
		t.Fatalf("unexpected local_name %q", got)
	}
}

func TestInitInvalidNacosDSNDoesNotFallback(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("local_name: local-fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	// Missing group/dataId must fail without attempting a network connection.
	t.Setenv(NACOS_ENV, "127.0.0.1:8848?namespace=test")
	if err := Init(path, "FORUM_FIXTURE"); err == nil {
		t.Fatal("configured but invalid Nacos source should fail startup")
	}
	if viper.GetString("local_name") != "" {
		t.Fatal("invalid Nacos source must not silently load local configuration")
	}
}

// TestNacosIntegration exercises the real startup adapter against an isolated,
// opt-in server with authentication enabled. It writes and deletes only unique
// test configuration keys. The namespace must be provisioned beforehand.
func TestNacosIntegration(t *testing.T) {
	dsn := os.Getenv("FORUM_NACOS_TEST_DSN")
	if dsn == "" {
		t.Skip("set FORUM_NACOS_TEST_DSN to the isolated loopback Nacos server DSN")
	}
	server, port, namespace, user, pass, _, _ := ParseNacosDSN(dsn)
	if (server != "127.0.0.1" && server != "localhost") || port == 0 ||
		namespace == "" || namespace == "public" || user == "" || pass == "" {
		t.Fatal("integration test requires a loopback server, dedicated namespace and credentials")
	}
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv(TRACER_ENV, "")
	group := "FORUM_SDK_TEST"
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	dataID := "forum-sdk-" + suffix + ".yaml"
	content := "local_name: forum-sdk-fixture\n"
	serverConfigs := []constant.ServerConfig{{IpAddr: server, Port: port, Scheme: "http"}}
	clientConfig := constant.ClientConfig{
		NamespaceId: namespace, Username: user, Password: pass, TimeoutMs: 5000,
		NotLoadCacheAtStart: true, CacheDir: t.TempDir(), LogDir: t.TempDir(),
	}
	publisher, err := clients.NewConfigClient(vo.NacosClientParam{
		ServerConfigs: serverConfigs, ClientConfig: &clientConfig,
	})
	if err != nil {
		t.Fatal("isolated Nacos publisher initialization failed")
	}
	defer publisher.CloseClient()
	publish := func(id, value string) {
		t.Helper()
		ok, err := publisher.PublishConfig(vo.ConfigParam{DataId: id, Group: group, Content: value})
		if err != nil || !ok {
			t.Fatalf("isolated Nacos PublishConfig failed: ok=%t err=%v", ok, err)
		}
	}
	setDSN := func(ns, g, id string) {
		t.Helper()
		q := url.Values{"namespace": {ns}, "username": {user}, "password": {pass}, "group": {g}, "dataId": {id}}
		t.Setenv(NACOS_ENV, fmt.Sprintf("%s:%d?%s", server, port, q.Encode()))
	}
	// Clean up only the unique keys written by this test.
	badID := "forum-sdk-invalid-" + suffix + ".yaml"
	authID := "forum-sdk-auth-" + suffix + ".yaml"
	defer func() {
		for _, id := range []string{dataID, badID, authID} {
			if ok, err := publisher.DeleteConfig(vo.ConfigParam{DataId: id, Group: group}); err != nil || !ok {
				t.Errorf("cleanup failed for %s: ok=%t err=%v", id, ok, err)
			}
		}
	}()
	publish(dataID, content)
	setDSN(namespace, group, dataID)
	if got, err := GetConfigFromNacos(NACOS_ENV); err != nil || got != content {
		t.Fatalf("authenticated Nacos configuration read failed: err=%v", err)
	}
	if err := Init("", "FORUM_FIXTURE"); err != nil {
		t.Fatal(err)
	}
	if got := viper.GetString("local_name"); got != "forum-sdk-fixture" {
		t.Fatalf("unexpected configuration value %q", got)
	}
	if got := os.Getenv(TRACER_ENV); got != group {
		t.Fatalf("unexpected tracer group %q", got)
	}

	setDSN(namespace, group+"-ABSENT", dataID)
	if got, err := GetConfigFromNacos(NACOS_ENV); err == nil || strings.TrimSpace(got) != "" {
		t.Fatal("wrong group must not return a successful configuration")
	}
	setDSN("public", group, dataID)
	if got, err := GetConfigFromNacos(NACOS_ENV); err == nil || strings.TrimSpace(got) != "" {
		t.Fatal("wrong namespace must not return a successful configuration")
	}
	setDSN(namespace, group, "forum-sdk-absent-"+suffix)
	if err := Init("", "FORUM_FIXTURE"); err == nil {
		t.Fatal("missing configuration must fail startup")
	}
	// A fresh key has no local SDK snapshot, so wrong credentials cannot pass
	// by reusing configuration previously read with valid credentials.
	publish(authID, content)
	wrongAuth := url.Values{"namespace": {namespace}, "username": {user}, "password": {pass + "-invalid"}, "group": {group}, "dataId": {authID}}
	t.Setenv(NACOS_ENV, fmt.Sprintf("%s:%d?%s", server, port, wrongAuth.Encode()))
	if got, err := GetConfigFromNacos(NACOS_ENV); err == nil || strings.TrimSpace(got) != "" {
		t.Fatal("invalid credentials must not retrieve a fresh configuration")
	}

	// Warm the exact cache key used by startup, then repeat the same denied
	// request. A fresh-key check alone does not exercise SDK snapshot fallback.
	setDSN(namespace, group, authID)
	cacheDir := "/tmp/nacos/cache/config"
	cacheKey := util.GetConfigCacheKey(authID, group, namespace)
	t.Cleanup(func() {
		// Remove only the unique fixture files owned by this test.
		for _, path := range []string{cache.GetFileName(cacheKey, cacheDir), cache.GetConfigEncryptedDataKeyFileName(cacheKey, cacheDir)} {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				t.Error("failed to remove isolated snapshot fixture")
			}
		}
	})
	if got, err := GetConfigFromNacos(NACOS_ENV); err != nil || got != content {
		t.Fatalf("could not warm isolated configuration snapshot: err=%v", err)
	}
	if got, err := cache.ReadConfigFromFile(cacheKey, cacheDir); err != nil || got != content {
		t.Fatal("expected an actual local SDK snapshot before checking invalid credentials")
	}
	t.Setenv(NACOS_ENV, fmt.Sprintf("%s:%d?%s", server, port, wrongAuth.Encode()))
	if got, err := GetConfigFromNacos(NACOS_ENV); err == nil || strings.TrimSpace(got) != "" {
		t.Fatal("invalid credentials must not recover a previously cached configuration")
	}
	// With a configured remote source, startup must also fail instead of
	// reading the explicit local development YAML.
	viper.Reset()
	localPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(localPath, []byte("local_name: local-fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Init(localPath, "FORUM_FIXTURE"); err == nil || viper.GetString("local_name") != "" {
		t.Fatal("startup with denied Nacos and a warm snapshot must fail closed")
	}
	publish(badID, "local_name: [")
	setDSN(namespace, group, badID)
	if err := Init("", "FORUM_FIXTURE"); err == nil {
		t.Fatal("invalid remote YAML must fail startup")
	}
}
