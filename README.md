# forum-be
木犀论坛后端仓库

mysql

websocket: 聊天

拆分成微服务microservice，使用grpc（protobuf）通信：
- gateway
- post
- user
- chat
- feed

casbin: 鉴权

redis: 点赞; 聊天; tag缓存; tag排行榜; 消息队列(pub-sub); hot post

log: zap

CI: .drone.yml

Kafka: 动态功能的消息队列

# 开发部署建议

- 个人分支：用于日常开发与提交。
- `dev`：用于开发环境部署与联调，对应 `forum-dev.muxistudio.xyz`。
- `main`：用于正式环境发布，对应 `forum.muxistudio.xyz`。

流程：个人分支开发完成后合入 `dev`，测试通过后再由 `dev` 合入 `main`。

原则：不在 `main` 直接开发，不将未完成代码合入 `dev`。

# 部署
配置了github action(比较暴力,没有去区分版本)
如果需要细粒度的版本控制:
在根目录下对每个微服务进行docker build即可

```
docker buildx build --platform linux/amd64 -t registry.cn-shenzhen.aliyuncs.com/muxi/forum-backend:$(tag) .
```

相关中间件:

1. redis
2. etcd
3. kafka
4. mysql



注册中心的相关配置是从环境变量中读取的

```
MICRO_REGISTRY_ADDRESS=localhost:2379
```

生成相关的proto代码需要先下载如下插件
```
go install github.com/go-micro/generator/cmd/protoc-gen-micro@latest
```

生成proto代码
```
protoc --proto_path=. --go_out=:. --micro_out=. path/your.proto
```

### Nacos 配置客户端

各微服务通过根模块 `config.Init` 一次性读取 Nacos 配置；服务注册仍使用原有 etcd / Kubernetes，
不受 Nacos SDK 升级影响。Nacos Go SDK 统一为 v2.3.6，原 `NACOSDSN` 的 namespace、group、
dataId、username/password 格式保持不变。例如：

```
NACOSDSN=nacos.example.internal:8848?namespace=forum&group=PROD&dataId=service.yaml&username=example&password=example
```

生产部署前，除原 HTTP 端口（用于认证等）外，还要确认各容器能访问对应的客户端 gRPC 端口
（默认 HTTP 端口 + 1000，例如 8848 → 9848）；反向代理或外置端口映射也须能转发该端口。
未设置 `NACOSDSN` 时保留本地配置文件加载；已配置 Nacos 时，SDK 配置读取失败、配置不存在/为空
或 YAML 解析失败将明确使启动失败。本次保留 SDK 默认快照策略（远程失败时仍可能读取 SDK 本地快照）。

可选集成测试仅应指向**本地隔离的、启用了认证并已创建独立 namespace 的 Nacos 实例**：

```sh
FORUM_NACOS_TEST_DSN='127.0.0.1:18848?namespace=local-sdk-test&username=example&password=example' go test ./config -run TestNacosIntegration -count=1
```

测试使用随机 dataId 写入并清理测试数据，验证真实 `config.Init`、group 和 namespace 隔离、
认证失败（无本地快照的配置）、缺失配置以及无效 YAML 的读取行为。
