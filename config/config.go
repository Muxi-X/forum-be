package config

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/common/constant"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
	"github.com/spf13/viper"
)

const (
	NACOS_ENV  = "NACOSDSN"
	TRACER_ENV = "TRACER"
)

type Config struct {
	Name string
}

func Init(cfg string, prefix string) error {
	c := Config{
		Name: cfg,
	}

	// 初始化配置文件
	if err := c.initConfig(prefix); err != nil {
		return err
	}

	return nil
}

func (c *Config) initConfig(prefix string) error {
	viper.SetConfigType("yaml")
	viper.AutomaticEnv()
	viper.SetEnvPrefix(prefix)

	// 未配置 Nacos 时仍支持本地开发；已配置远程源时，启动失败不能悄悄降级。
	if os.Getenv(NACOS_ENV) == "" {
		log.Println("未配置 Nacos，使用本地配置文件...")
		if c.Name != "" {
			viper.SetConfigFile(c.Name)
		} else {
			viper.AddConfigPath("./conf")
			viper.SetConfigName("config")
		}

		// viper 解析本地配置文件
		if err := viper.ReadInConfig(); err != nil {
			return fmt.Errorf("本地配置加载失败: %w", err)
		}
		return nil
	}

	content, err := GetConfigFromNacos(NACOS_ENV)
	if err != nil {
		return err
	}
	if err := viper.ReadConfig(bytes.NewBufferString(content)); err != nil {
		return fmt.Errorf("Nacos 配置解析失败: %w", err)
	}

	return nil
}

func GetConfigFromNacos(env string) (string, error) {
	dsn := os.Getenv(env)
	if dsn == "" {
		log.Printf("%s 环境变量未设置", env)
		return "", errors.New("环境变量未设置")
	}

	server, port, namespace, user, pass, group, dataId := ParseNacosDSN(dsn)
	// v2 会在 group 为空时默认使用 DEFAULT_GROUP；保留原 v1 要求显式配置的语义。
	if server == "" || port == 0 || port > 65535 || group == "" || dataId == "" {
		return "", errors.New("Nacos DSN 缺少有效的 server、port、group 或 dataId")
	}
	os.Setenv(TRACER_ENV, group) // 给 tracer 设置采样概率和上报频率用

	serverConfigs := []constant.ServerConfig{
		{
			IpAddr: server,
			Port:   port,
			Scheme: "http",
		},
	}

	clientConfig := constant.ClientConfig{
		NamespaceId:         namespace,
		Username:            user,
		Password:            pass,
		TimeoutMs:           5000,
		NotLoadCacheAtStart: true,
		DisableUseSnapShot:  true, // 请求失败必须报告错误，不允许隐式使用旧配置。
		CacheDir:            "/tmp/nacos/cache",
		LogDir:              "/tmp/nacos/log",
	}

	configClient, err := clients.NewConfigClient(vo.NacosClientParam{
		ServerConfigs: serverConfigs,
		ClientConfig:  &clientConfig,
	})
	if err != nil {
		return "", fmt.Errorf("Nacos 初始化失败: %w", err)
	}
	defer configClient.CloseClient()

	content, err := configClient.GetConfig(vo.ConfigParam{
		DataId: dataId,
		Group:  group,
	})
	if err != nil {
		return "", fmt.Errorf("Nacos 拉取配置失败: %w", err)
	}
	// SDK 对不存在的配置可能返回空字符串而无错误；禁止带着空配置启动。
	if strings.TrimSpace(content) == "" {
		return "", errors.New("Nacos 配置不存在或为空")
	}
	return content, nil
}

func ParseNacosDSN(dsn string) (server string, port uint64, ns, user, pass, group, dataId string) {

	parts := strings.SplitN(dsn, "?", 2)
	host := parts[0]
	params := url.Values{}

	if len(parts) == 2 {
		params, _ = url.ParseQuery(parts[1])
	}

	hostParts := strings.Split(host, ":")
	server = hostParts[0]
	if len(hostParts) > 1 {
		p, _ := strconv.Atoi(hostParts[1])
		port = uint64(p)
	} else {
		port = 8848
	}

	ns = params.Get("namespace")
	if ns == "" {
		ns = "public"
	}

	user = params.Get("username")
	pass = params.Get("password")
	group = params.Get("group")
	dataId = params.Get("dataId")
	return
}
