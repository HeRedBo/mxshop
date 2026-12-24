# mxshop 现代化重写指导（旧版为目标 → 再升级新版）

> 用途：用**当前最新 Go 技术栈**从零重写旧版微服务（mxshop-api + mxshop_srvs 的业务），完成后再按新版（mxshop/）的架构思路迭代升级。
> 配套文档：`mxshop学习梳理.md`（项目结构、调用流程、新版亮点、第 11 章现代化选型替换表）。
> 电子书：`.../00 电子书【耗时整理‖免费分享：cunlove.cn】/06 ~ 15`（旧版阶段）、`16 ~ 28`（新版阶段）。

---

## 0. 总原则（先看这 5 条）

1. **旧代码只当"业务说明书"，不当"写法范本"**——业务照旧版抄（接口、字段、流程），写法按本文档的现代栈重写
2. **先跑通一条线，再复制扩面**：P1 的 user 链路是模板，goods/inventory/order 都是套同一套骨架
3. **每个阶段有验收标准**，验收过了才进下一阶段，不一口气全做
4. **一个大阶段只引入一个新中间件**（P1 引入 Consul/Nacos，P3 分布式锁，P5 ES……），排障不迷路
5. 新项目 module 名用 `github.com/<你的名字>/mxshop`（不要用裸名 `mxshop`）

### 总路线图

| 阶段 | 目标 | 对应旧版/电子书 | 验收一句话 |
|---|---|---|---|
| P0 | 脚手架 + 公共包 | — | `go build ./...` 过 + hello 接口能跑 |
| P1 | **user 链路**（web→srv→MySQL） | user_srv + user-web / 06~07 | 注册→登录→带 JWT 查用户列表 全通 |
| P2 | goods 链路 | goods_srv + goods-web / 08~09 | 商品列表/详情/新增 全通 |
| P3 | inventory 链路 | inventory_srv / 10 | 扣库存接口 + redis 分布式锁 并发安全 |
| P4 | order 链路（含购物车） | order_srv + order-web / 11 | 下单→扣库存→订单落库 全通 |
| P5 | ES 搜索 | ES 搜索微服务 / 12 | 关键词能搜到商品 |
| P6 | 可观测 + 限流 | 链路追踪限流 / 14 | Jaeger 看到全链路 + 日志带 trace_id + /metrics 有数据 |
| P7 | **架构升级**（对标新版 mxshop） | 16~28 | 四层结构 + wire + DTM 下单补偿 |

---

## 1. 技术选型基线（写进 go.mod 就照这个）

```
go 1.26+（装当前最新稳定版即可）
gin v1.10+
github.com/go-playground/validator/v10
go.uber.org/zap（或标准库 log/slog）
gorm.io/gorm v1.30+ + gorm.io/driver/mysql
github.com/redis/go-redis/v9
github.com/golang-jwt/jwt/v5
github.com/google/uuid
google.golang.org/grpc v1.6x+ 、google.golang.org/protobuf
go.opentelemetry.io/otel + otelgin + otelgrpc + otlptracehttp
github.com/hashicorp/consul/api
github.com/nacos-group/nacos-sdk-go/v2
github.com/google/wire v0.7+（P7 才用，P0~P6 手写构造函数）
golang.org/x/crypto（bcrypt/argon2）
工具：protoc + protoc-gen-go + protoc-gen-go-grpc、wire、air（热重载）、golangci-lint、govulncheck
```

### 禁止清单（出现即改）

`dgrijalva/jwt-go`、`satori/go.uuid`、`go-redis v8`、`olivere/elastic/v7`、`opentracing`/`jaeger-client-go`/`grpc-opentracing`、`pkg/errors`、`nacos-sdk-go v1`、`io/ioutil`、`rand.Seed`、`interface{}`（用 `any`）、明文密钥。

> 完整的"旧包 → 新包 + API 变化"见 `mxshop学习梳理.md` 第 11.1 节。

---

## 2. 新项目目录约定（推荐：单仓库多服务进程）

一个 git 仓库，里面按旧版逻辑拆成多个 `cmd`，**web 和 srv 仍是两个独立进程独立部署**——这样既跑的是旧版架构（HTTP 层 + gRPC 层分离），又和将来新版 mxshop 的单仓库结构同构，P7 过渡时不用大搬家。

```
new-mxshop/
├── go.mod                          # module github.com/<you>/mxshop
├── cmd/                            # 每个进程一个 main.go
│   ├── user-web/main.go            # gin HTTP  :8021
│   ├── user-srv/main.go            # gRPC       :50051
│   ├── goods-web/  goods-srv/
│   ├── inventory-srv/
│   └── order-web/  order-srv/
├── pkg/                            # 公共包（所有服务共用）
│   ├── logger/    # zap 初始化
│   ├── config/    # viper/yaml 加载
│   ├── errs/      # 标准库 errors 封装 + 业务错误码
│   ├── registry/  # consul 注册/发现
│   ├── interceptor/ # grpc 拦截器（日志/trace/鉴权）
│   └── tracing/   # otel 初始化（P6）
├── api/proto/                      # 所有 *.proto 集中放
│   └── user/v1/user.proto
├── internal/
│   ├── user/
│   │   ├── web/    # gin 路由、handler、middleware、forms
│   │   └── srv/    # grpc 实现、model、dao
│   ├── goods/ ... inventory/ ... order/ ...
├── configs/
│   ├── user-web.yaml   user-srv.yaml ...
└── docs/                           # mxshop学习梳理.md、本文档、.qoder/rules 指路
```

配置策略（分两步走）：
- **P0~P1 起步**：先用 `configs/*.yaml` 本地文件跑通（最快见效）
- **P1 收尾时**：再接 Nacos 配置中心（`nacos-sdk-go/v2`）——旧版的"配置中心"是必学点，别丢

---

## 3. P0 脚手架（半天）

- [ ] `go mod init github.com/<you>/mxshop`；安装 protoc 三件套 + air + golangci-lint
- [ ] `pkg/logger`：zap 初始化（按环境区分 console/json，输出带调用行）
- [ ] `pkg/config`：viper 读 `configs/<app>.yaml`，结构体 + 环境变量覆盖
- [ ] `pkg/errs`：`errors.New/Wrap/Is` 标准库 + 业务错误码枚举（仿旧版 `utils/status.go`）
- [ ] `cmd/user-web` 起一个 gin `/healthz` 调通；`air` 热重载
- [ ] 起 MySQL/Redis/Consul/Nacos 的 docker-compose 文件（旧的 4 条 docker run 写进 `docker-compose.yml`）

**验收**：`go build ./... && go vet ./...` 通过；curl `/healthz` 返回 200。

---

## 4. P1 user 链路（第一个完整样板，最重要）

### 4.1 定 proto（照旧版 `mxshop_srvs/user_srv/proto/user.proto` 抄字段）

```bash
protoc --go_out=. --go_opt=paths=source_relative \
       --go-grpc_out=. --go-grpc_opt=paths=source_relative \
       api/proto/user/v1/user.proto
```

注意：新版 protoc-gen-go-grpc 生成的 Server 接口必须嵌入 `UnimplementedUserServer`（旧课程已是这个写法）。

### 4.2 user-srv（gRPC 服务）

- [ ] gorm 建 model（`User` 表：id/password/mobile/nick_name/birthday/gender/role），写迁移
- [ ] 密码哈希：**bcrypt 或 argon2**（`golang.org/x/crypto`），不用旧版的 md5+pbkdf2 组合
- [ ] 实现 proto 里的用户接口（校验手机号存在、按手机号查、按 id 查、用户列表分页）
- [ ] 启动：`net.Listen` + `grpc.NewServer()` + 注册健康检查 `grpc_health_v1`
- [ ] **服务注册 Consul**（`consul/api`）：启动 Register、进程退出 Deregister；健康检查地址**别硬编码 IP**（旧版写死 192.168.0.103），用配置项
- [ ] 优雅退出：`signal.NotifyContext` + `GracefulStop()`
- [ ] 本地 yaml 配置启动 4 小件：name/mysql/consul/port

**验收**：`grpcurl -plaintext 127.0.0.1:50051 list` 能看到服务；Consul 控制台 8500 有 user-srv。

### 4.3 user-web（gin API 层）

- [ ] 路由分组 `/v1/user/...`：图形验证码（base64Captcha）、发短信（**阿里云可 mock 掉**）、注册、登录
- [ ] JWT 用 `golang-jwt/jwt/v5`：`jwt.RegisteredClaims` + `errors.Is(err, jwt.ErrTokenExpired)` 判过期；密钥从配置/环境变量来
- [ ] 鉴权中间件 + 登录态处理（旧版把用户信息塞 redis / 自定义 claims）
- [ ] 参数校验：validator/v10 中文翻译 + 自定义 `mobile` 校验器（照旧版 `validator/validators.go` 写法，API 没变）
- [ ] **服务发现调 user-srv**：
  - 首选：保留课程方案 `grpc-consul-resolver` + `grpc.NewClient("consul://127.0.0.1:8500/user-srv")`
  - 若该库与新 grpc-go 不兼容：自己查 Consul `Agent().Services()`/`Health().Service()` 取节点，用 `grpc.NewClient("dns:///ip:port")` 或实现自定义 resolver（这一步是很好的学习点）
- [ ] **接 Nacos 配置中心**：`nacos-sdk-go/v2` 拉 `user-web.json` / `user-srv.json` 替换本地 yaml（旧版的配置中心玩法）
- [ ] **修掉旧版的优雅退出 bug**：不用 `Router.Run()`，改用 `http.Server{Handler: r, ReadHeaderTimeout: ...}` + goroutine + `Shutdown(ctx)`

**验收**：注册→登录→带 token 访问用户列表全流程通过；改 Nacos 配置重启生效；Ctrl+C 能打印优雅退出日志。

> 这一步做完等于把整套骨架摸清，并且比旧版代码更干净。**重写过程中可使用 Qoder 加速**：在新项目 `.qoder/rules/` 放一条规则指向 `docs/` 下两份文档（做法见上一轮对话）。

---

## 5. P2 goods 链路

- [ ] proto：Category/Brand/Banner/Goods + 分页筛选（照旧版 `goods_srv/proto/goods.proto`）
- [ ] goods-srv：分类层级（parent_id/level）、品牌、轮播、商品 CRUD + 列表（price 字段用 `int64` 分 或 decimal 字符串，别用 float）
- [ ] goods-web：全部 HTTP 接口 + 鉴权中间件复用 P1
- [ ] 阿里云 OSS 上传可跳过（旧版 oss-web 单独服务，想学时再接）

**验收**：Postman 走通 新增分类→新增品牌→新增商品→商品列表→商品详情。

---

## 6. P3 inventory 链路（分布式锁是核心）

- [ ] inventory-srv：库存表 `stocks(goods_id, stocks)`，`Sell` 扣减 / `Reback` 回滚接口
- [ ] **分布式锁**：`go-redsync/v4`（`redis/go-redis/v9` 兼容）+ 锁带 TTL、`Unlock` 前检查，扣库存必须幂等（`where stocks >= n` 原子更新或事务）
- [ ] 并发验证：起 100 个协程并发扣同一商品，库存不超扣、不为负

**验收**：并发测试脚本（`go test -race` 或 main 里 `errgroup`）通过；日志能看到抢锁/放弃。

---

## 7. P4 order 链路

- [ ] Redis 购物车（hash：`cart:{userId}` → `{goodsId: nums}`）增删改查
- [ ] order-srv：订单表 + 订单商品表；下单流程 = 校验购物车 → 调 inventory `Sell` → 写订单（此时先走"先扣库存再建单"的简单版；分布式事务留 P7）
- [ ] 订单超时取消先不做（旧版是 rocketmq 延时消息，属可选）
- [ ] order-web：下单、订单列表、订单详情、购物车接口

**验收**：购物车→下单→库存减少→订单能查到完整明细。

---

## 8. P5 ES 搜索（+ 旧版跳过项）

- [ ] `elastic/go-elasticsearch/v8`（旧版 olivere/elastic 已归档）：建 goods 索引、goods-srv 里新增搜索接口、goods-web 暴露搜索路由
- [ ] 可选补课：oss-web 图片上传（按需）、userop-web（地址/收藏/留言，套用同模板）

**验收**：页面输入关键词能搜到对应商品。

---

## 9. P6 可观测 + 限流（旧版第 19 周内容用新栈实现）

- [ ] **OpenTelemetry**（替换旧 opentracing）：`pkg/tracing` 初始化 `otlptracehttp` → Jaeger（接收 OTLP，4318）；gin 挂 `otelgin`、grpc 挂 `otelgrpc`，跨服务自动传 span
- [ ] 日志带 trace_id：自写 zap 字段插件或接 otelzap（课程新版 `pkg/log/otelzap.go` 可参考）
- [ ] `/metrics` 挂 Prometheus（gin-metrics 或手写）
- [ ] Sentinel 限流（`alibaba/sentinel-golang`）或自写令牌桶（最新版 sentinel 仍在维护，可继续用）
- [ ] 把旧版的 `tracing.go` 中间件删干净，不要两套并存

**验收**：Jaeger UI 看到 `user-web → user-srv` 一条完整链路；日志行里有 trace_id；`/metrics` 有 QPS 指标。

---

## 10. P7 架构升级（对标新版 mxshop，选做/进阶）

至此功能范围 = 旧版。接下来按新版 `mxshop/` 的亮点把架构再上一档，**不需要再换语言/包**，是纯结构升级：

- [ ] **四层结构**：每个服务重排为 `controller → service → data → domain`（业务放 service、数据访问放 data、领域模型/接口放 domain）
- [ ] **wire 依赖注入**：先挑 user-srv 写 `wire.go`（ProviderSet）→ `wire` 生成 `wire_gen.go`，跑通后逐个服务迁移
- [ ] **统一 app 生命周期**：仿 `gmicro/app` 自己封装（启动日志/健康检查/metrics/pprof 自动挂载/优雅退出），一个 `app.Run()` 收口
- [ ] **DTM saga 分布式事务**（对照 `mxshop/app/order/srv/internal/service/v1/order.go`）：下单 = 库存 `Sell` + 订单 `CreateOrder` 两个分支，各配补偿分支
- [ ] **接口瘦身**：proto 用 protoc 插件生成 gin 路由（课程 `tools/codegen` 思路，可选）

**验收**：任选一个服务完成四层 + wire；下单流程走 DTM saga，能演示失败自动补偿。

---

## 11. 每阶段工作流（配合 Agent/Qoder 的用法）

1. 把该阶段任务丢给 Agent 前，先说清"按 `docs/mxshop现代化重写指导.md` Px 节做，完成标准是 xxx"
2. 一次只让 Agent 做**一个服务的一个进程**（比如只做 user-srv），做完立刻按验收清单手动跑
3. 每阶段结束提交一次 git，并把踩到的坑记进 `docs/踩坑记录.md`——下一阶段复制模式时会省很多事
4. 新项目初始化时建 `.qoder/rules/mxshop-baseline.md` 指向 `docs/` 两份文档，Agent 每次自动带上基线（模板见之前对话）

---

## 12. 排险清单（照着做基本不会卡死）

- `grpc-go` 新版的 `grpc.NewClient` 替代 `grpc.DialContext`，不用 `WithBlock`；`insecure.NewCredentials()` 替代 `WithInsecure()`
- proto 生成后忘记注册服务 → 报 `unknown service`；检查 `RegisterUserServer` 有没有调
- Consul 健康检查写 grpc 端口，地址别写死 localhost 以外的 IP
- go-redis v9 的 `SetNX/ZAdd` 签名和 v8 不一样，编译器会提醒
- `*gin.Context` 别跨 goroutine（异步用 `c.Copy()`）
- 所有密码/密钥从配置或环境变量来，`.env` 和 `configs/*.local.yaml` 进 `.gitignore`
- 每个阶段跑一次 `govulncheck ./...` 和 `go test -race ./...`
- 遇到模糊时回查 `mxshop学习梳理.md` 第 11 章；仍不清楚先用最朴素的写法保证跑通，别引额外框架

---

## 附：旧版电子书章节与阶段对应速查

| 阶段 | 电子书编号 | 主题 |
|---|---|---|
| P1 | 06、07 | 用户 web 服务（zap/viper/validator/JWT/验证码/短信）→ 服务注册发现、配置中心、负载均衡 |
| P2 | 08、09 | 商品 grpc 服务 → 商品 gin 层、oss 图片服务 |
| P3 | 10 | 库存服务、分布式锁 |
| P4 | 11 | 订单、购物车微服务 |
| P5 | 12 | Elasticsearch 搜索微服务 |
| P6 | 13、14、15 | 分布式事务理论 → 链路追踪/限流熔断/降级 → API 网关、部署 |
| P7 | 16 ~ 28 | 开发规范、设计模式、日志包、代码生成、三层结构、grpc 封装、可观测、监控、K8s |
