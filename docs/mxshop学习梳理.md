# mxshop 学习梳理（三仓库关系 · 启动 · 新版重构路线 · 框架对比）

> 基于源码实际读码整理，时间：2026-12-24
> 源码根目录：`/Volumes/T7/学习/慕课体系课 Go开发工程师全新版/00 源码/mxshop/go源码`
> 配套电子书：`/Volumes/T7/学习/慕课体系课 Go开发工程师全新版/00 电子书/...`

---

## 0. 一句话看懂

- **`mxshop-api`** = 大门（HTTP 接口层，gin），接前端请求，转 gRPC 调后端
- **`mxshop_srvs`** = 后厨（微服务层，gRPC 服务），真正干活（查库、写库）
- **`mxshop`** = **同一套业务的第二季重写版**（课程第 21 周起），api + srv 合进一个仓库，用课程自研的 `gmicro` 微服务框架封装（借鉴 kratos / go-zero 但不直接用它们），配 wire 依赖注入 + OpenTelemetry 链路追踪

---

## 1. 三个仓库角色对照

| 仓库 | 角色 | 技术 | 谁调用它 |
|---|---|---|---|
| `mxshop-api/user-web`、`goods-web`、`order-web`、`oss-web`、`userop-web` | **API 层（BFF）**：路由、参数校验、JWT 鉴权，转 gRPC | gin（HTTP 框架） | 浏览器 / 前端 |
| `mxshop_srvs/user_srv`、`goods_srv`、`inventory_srv`、`order_srv`、`userop_srv` | **服务层（微服务）**：业务逻辑 + 数据访问 | gRPC（远程调用协议）+ gorm | api 层 |
| `mxshop/` | **第二季重构版**：一个仓库里同时有 api 层和服务层 | 自研 gmicro（gin + gRPC 封装）+ wire + OpenTelemetry | 学完旧版后的进阶 |

电子书对应关系：
- **06 ~ 15 号文件夹** → 旧版（`mxshop-api` + `mxshop_srvs`）
- **16 ~ 28 号文件夹** → 新版（`mxshop/`）+ 进阶工具链（日志包、代码生成、k8s、devops）

---

## 2. 调用流程

### 2.1 旧版（以登录为例）

```
浏览器
  │ POST /v1/user/login (HTTP + JSON)
  ▼
mxshop-api/user-web       ← API 层：gin 路由 → 校验 → 验证码/JWT
  │ gRPC 调用 CheckPassWord（先问 Consul：user-srv 的地址和端口）
  ▼
mxshop_srvs/user_srv      ← 服务层：handler → gorm 查 MySQL
  │
  ▼ 返回用户信息 → user-web 签发 JWT → 返回浏览器
```

### 2.2 新版 `mxshop/`（结构相同，分层更严）

```
浏览器 → app/mxshop/api（网关：controller → service → data/rpc）
        → gRPC（经 Consul 发现）→ app/{user,goods,order,inventory}/srv（controller → service → data → domain）
        → MySQL / Redis / ES
```

下单场景额外经 DTM 做分布式事务（见 6.6）。

---

## 3. 外部组件是干嘛的（大白话）

| 组件 | 是什么 | 谁出品 | 你需要关心吗 |
|---|---|---|---|
| Consul | 服务注册中心：服务启动登记地址，调用方查"通讯录"找到它 | HashiCorp | 要，跑通必装 |
| Nacos | 配置中心（旧版放配置）+ 限流规则源（新版） | 阿里开源 | 要，旧版必装 |
| gRPC + protobuf | 服务间远程调用协议，二进制编码比 HTTP JSON 快 | Google 开源 | 要，核心概念 |
| Jaeger | 链路追踪面板：一次请求跨了哪些服务、每段耗时 | Uber 开源 | 学到第 19 周再装 |
| Elasticsearch | 全文搜索引擎，做商品搜索 | Elastic | 学到第 16 周再装 |
| DTM | 分布式事务管理器，跨服务保证"要么全成，要么补偿" | dtm-labs 开源 | 学新版 order 时了解 |
| wire | 依赖注入代码生成器：自动帮你把各层 new 出来并组装 | Google 开源 | 学新版时了解 |
| Kratos | B站开源的 Go 微服务框架（本项目只在局部引用/借鉴） | Bilibili | 了解即可 |
| go-zero | 微众银行开源的 Go 微服务框架 | 微众银行 | 了解即可（本项目只用了它的 `mr` 并发工具包） |

---

## 4. 技术栈清单

**必装（跑通用户链路）**：Go 1.19+、MySQL、Redis、Consul（8500）、Nacos（8848）
**可选（学到对应章节再装）**：Elasticsearch / Jaeger / DTM / RocketMQ（仅 order_srv 测试代码用）
**可跳过**：阿里云 OSS / 短信（课程配置文件里的 key 已失效，跳过不影响核心）

### 版本年份提醒

- 旧版 `mxshop-api` / `mxshop_srvs`：go 1.15、gin 1.6/1.7、grpc 1.32 → **约 2021 年初**
- 新版 `mxshop`：go 1.19、otel 1.11、wire 0.5 → **约 2022 年底**
- 结论：**学习复刻不用升级**，原样能跑。真要留意：
  1. `dgrijalva/jwt-go` 已停维护有安全漏洞，上生产换 `golang-jwt/jwt`
  2. 配置里 `192.168.0.103/104`、阿里云 key 全是课程作者的，必须改
  3. `mxshop/cmd/user/user.go` 有笔误：导入包是 `app/user/srv` 却写 `admin.NewApp`，应改 `srv.NewApp`，否则 build 失败
  4. `mxshop_srvs/user_srv/main.go` 注册 Consul 的 IP 硬编码 `192.168.0.103`，本地要改 `127.0.0.1`

---

## 5. 最小启动路径（旧版 user 链路）

```bash
# 1. 起中间件（Docker 最省事）
docker run -d --name mysql  -p 3306:3306 -e MYSQL_ROOT_PASSWORD=root mysql:8
docker run -d --name redis  -p 6379:6379 redis
docker run -d --name consul -p 8500:8500 consul
docker run -d --name nacos  -p 8848:8848 -e MODE=standalone nacos/nacos-server:v2.1.0

# 2. 往 Nacos 填配置（仓库自带课程缓存下来的配置，直接抄）
#    mxshop-api/tmp/nacos/cache/config/user-web.json@@dev@@xxx
#    mxshop_srvs/tmp/nacos/cache/config/user-srv.json@@dev@@xxx
#    在 Nacos 控制台(localhost:8848, nacos/nacos，注意命名空间选 public 或新建对应 UUID)
#    把两个 json 粘进去，group=dev，dataid 对齐 config-debug.yaml
#    把 json 里 192.168.0.104 / 192.168.0.103 全改 127.0.0.1

# 3. 改两个配置文件的 nacos 地址
#    mxshop_srvs/user_srv/config-debug.yaml  host 改 127.0.0.1，port 改 8848
#    mxshop-api/user-web/config-debug.yaml   host 改 127.0.0.1，port 改 8848

# 4. 先起服务层，再起 API 层
cd mxshop_srvs/user_srv && go run main.go     # 注册到 Consul
cd mxshop-api/user-web  && go run main.go     # 监听 8021，Postman 访问

# 5. 建表（若数据库为空）
cd mxshop_srvs/user_srv && go run model/main/main.go
```

---

## 6. 电子书学习路线（快速吸收精髓）

**不要一上来全部跑起来。** 一阶段跑通一条链路（读代码 → 改一点 → 跑起来验证），其余服务基本是套娃。

| 阶段 | 电子书编号 | 学什么 |
|---|---|---|
| 阶段 1（核心） | 06 ~ 07 | user_srv + user-web 全链路：zap、viper、JWT、验证码、Consul 服务发现、Nacos 配置中心 |
| 阶段 2 | 08 ~ 11 | goods / inventory（分布式锁）/ order（购物车 + 订单） |
| 阶段 3 | 12 ~ 15 | ES 搜索、分布式事务理论、链路追踪、限流熔断、API 网关部署 |
| 阶段 4（进阶，对应 `mxshop/`） | 16 ~ 28 | 三层代码结构、wire、gRPC 封装、可观测、Prometheus 监控、K8s、DevOps |

读码顺序（每个服务通用）：`main.go`（怎么启动/注册）→ `initialize/`（配置、DB 加载）→ `handler/`（业务）→ `model/`（表结构）。

---

## 7. `mxshop/` 新版重构路线详解

### 7.1 新版不是"只有 api"，服务层在 `app/<服务>/srv`

```
mxshop/
├── cmd/                        # 6 个启动入口，每个服务一个
│   ├── shop/api.go             # → app/mxshop/api     (店铺 API 网关)
│   ├── admin/admin.go          # → app/mxshop/admin   (管理后台 HTTP)
│   ├── user/user.go            # → app/user/srv       (用户服务 gRPC)
│   ├── goods/goods.go          # → app/goods/srv      (商品服务 gRPC)
│   ├── order/order.go          # → app/order/srv      (订单服务 gRPC)
│   └── inventory/inventory.go  # → app/inventory/srv  (库存服务 gRPC)
├── configs/<服务>/*.yaml       # 每个服务一份本地 yaml 配置
├── gmicro/                     # ★ 课程自研微服务框架（见 7.2）
├── pkg/                        # 日志、错误、app 生命周期等通用包
├── api/<服务>/v1/              # protobuf 定义（含 *_gin.pb.go 自动生成 HTTP 路由）
└── app/
    ├── mxshop/api/             # API 层（网关），内含 internal/{controller,service,data,domain}
    ├── mxshop/admin/           # 管理后台
    ├── user/srv/               # 服务层（gRPC）
    ├── goods/srv/              # 服务层
    ├── order/srv/              # 服务层
    ├── inventory/srv/          # 服务层
    └── pkg/                    # options（mysql/redis/nacos/jwt/tracing...）、code、gorm、translator
```

你看到"只有 api"，是因为 `app/mxshop/` 下确实只有 `api` 和 `admin` 两个目录——**真正的服务层在 `app/` 根下按服务名分开**（`app/user/srv` 等），不在 `app/mxshop/` 里面。

### 7.2 框架基座不是 Kratos，是自研 `gmicro`

`gmicro/doc.go` 原文说明了为什么不用现成框架：

> 1. go 还没有像 java spring 一样大一统的框架
> 2. 公司里不同人会选不同框架，系统被绑死
> 3. 用 kratos/go-zero 会受限，gorm、监控等组件不一定都有
> 4. 框架可能提供不了特殊功能
> 5. 可以用 kratos，但不能丧失自己搭底层的能力
> 6. 熟悉细节最好的方式是自建框架再使用，比如"把日志打印到 jaeger"
> 7. 很多人用 kratos 不看细节和源码，逐渐成了 CRUD boy
> 结论：自己搭一套 gin + grpc 的微服务框架

`gmicro` 包含：
- `gmicro/app`：服务生命周期统一管理（启动、优雅退出、注册、健康检查、metrics、pprof）
- `gmicro/server/restserver`：gin HTTP 服务封装（middlewares：cors、tracing、metrics、recovery...）
- `gmicro/server/rpcserver`：gRPC 服务封装（serverinterceptors / clientinterceptors、selector 负载均衡、resolver）
- `gmicro/registry/consul`：服务注册/发现
- `gmicro/code` + `gmicro/core/{metric,trace}`：错误码、指标、追踪

Kratos 实际使用量：整个仓库只有 3 处 import（`api/metadata/metadata_http.pb.go` 用 `transport/http/binding`、`gmicro/server/rpcserver/selector/node/ewma/node.go` 用 `errors`、以及 `transport/http`），**是借鉴+局部引用，不是框架基座**。go-zero 只用了 `core/mr` 并发工具包（`app/goods/srv/internal/service/v1/goods.go`）。

### 7.3 四层代码结构（新版的工程化核心）

每个服务（srv 和 api 都一样）内部按职责分层：

```
controller/  ← 接收请求，参数校验、转 DTO（不写业务）
service/     ← 业务逻辑（可写单元测试，如 service/v1/user_test.go）
data/        ← 数据访问（gorm、redis、ES）
domain/      ← 领域模型/接口定义（DTO、DO、repository 接口）
```

调用方向只能是 `controller → service → data`，反过来不行。好处：业务逻辑不依赖 gin/gRPC 具体类型，换传输协议不用改业务。

### 7.4 wire 依赖注入

每个 srv 有 `wire.go`（写 ProviderSet 声明）+ `wire_gen.go`（`wire` 命令自动生成的组装代码）。`NewApp` 里用 `wire` 拼出整条依赖链，不用手写一堆 new。改完 `wire.go` 后需重跑 `wire` 命令（`go install github.com/google/wire/cmd/wire`）。

### 7.5 配置方式变化

| | 旧版 | 新版 |
|---|---|---|
| 配置放哪 | Nacos 配置中心（启动去拉 json） | `configs/<服务>/*.yaml` 本地文件 |
| Nacos 作用 | 配置中心 | 只做 Sentinel 流控规则数据源（dataid=flow, group=sentinel-go） |
| 注册中心 | Consul | Consul（不变） |

### 7.6 DTM 分布式事务（新版 order）

下单流程用 DTM saga（`app/order/srv/internal/service/v1/order.go`）：

```
Add(库存服务 /Inventory/Sell        , 补偿 /Inventory/Reback   , 扣库存请求)
Add(订单服务 /Order/CreateOrder     , 补偿 /Order/CreateOrderCom, 建订单请求)
saga.WaitResult = true; saga.Submit()
```

任意一步失败，DTM 自动调对应补偿接口回滚，解决"扣了库存但建单失败"的跨服务不一致问题。配置在 `configs/order/srv.yaml` 的 `dtm:` 段（gRPC 36790 / HTTP 36789）。

### 7.7 新版亮点汇总（比旧版多了什么）

1. **自研 gmicro 框架**：统一 app 生命周期（启动/优雅退出/健康检查/metrics/pprof 自动装配），一份代码到处复用
2. **四层代码结构**（controller/service/data/domain）+ **wire 依赖注入**，旧版是 handler 一把梭
3. **链路追踪升级**：旧版 opentracing + jaeger-client-go（手动埋点）→ 新版 **OpenTelemetry + Jaeger**，并配 `otelzap` 让日志自动带 trace_id
4. **可观测三件套**：trace（链路）+ metrics（Prometheus `/metrics`）+ log（zap 封装 + 切割）
5. **DTM 分布式事务**（order saga 补偿）
6. **Sentinel 限流熔断**（规则从 Nacos 拉，server.limit 开关）
7. **统一错误码体系**：`gmicro/code` + `pkg/errors`（带堆栈、cause、code 的 errors 封装）
8. **单元测试**：service 层有 `user_test.go`
9. **API 层与 admin 后台分离**：`app/mxshop/api`（前台网关）vs `app/mxshop/admin`（管理后台）
10. **protobuf 生成 HTTP 路由**：`api/*/v1/*_gin.pb.go` 由 protoc 插件生成 gin 路由（旧版是手写 proto + 手写 pb.go）
11. **本地 yaml 配置 + 结构化 options**（`app/pkg/options/*.go`），配置项有默认值和 flag 覆盖
12. **K8s 部署**（电子书 26~27，Dockerfile / manifest）

### 7.8 新版已知小坑

- `cmd/user/user.go` 里 `admin.NewApp("user-server")` 应为 `srv.NewApp(...)`（package 名是 `srv`）
- `configs/order/srv.yaml` 的 telemetry.Name 写成了 `mxshop-inventory-srv`（复制粘贴残留）
- `configs/user/srv.yaml` 里 nacos.host 是课程作者的云 IP `39.107.30.137`，本地跑要改

---

## 8. 旧版有没有链路追踪？

**有**。第 19 周内容（电子书 14 号文件夹「链路追踪、限流、熔断、降级」）。

实现方式：`opentracing` + `uber/jaeger-client-go`
- API 层：gin 中间件 `middlewares/tracing.go`（在 `goods-web`、`order-web` 里，`user-web` 没有——它是第 9 周先做的，当时还没讲链路追踪），用 `jaegercfg` 创建 tracer，设置 `parentSpan`
- 服务层：`mxshop_srvs/order_srv/utils/otgrpc`（grpc-opentracing 拦截器），跨服务传递 span 上下文
- 配置：Jaeger 地址放在 Nacos 配置 json 的 `jaeger` 字段

新旧对比：旧版是 **opentracing（已归档）+ jaeger 客户端 SDK，手动在各处传 span**；新版是 **OpenTelemetry（CNCF 标准，opentracing 的继任者）+ otelzap**，gRPC/HTTP 拦截器自动埋点，日志与链路自动关联。

---

## 9. Kratos vs go-zero 对比

### 9.1 两者是什么

- **Kratos**：B站开源的 Go 微服务框架（go-kratos/kratos v2），定位"微服务治理的通用底座"
- **go-zero**：微众银行开源的 Go 微服务框架，定位"开箱即用的高并发生成器 + 运行时库"

### 9.2 Kratos 好处 / 不足

好处：
- 模块化可插拔：transport / registry / middleware / selector 都是接口，自由替换（consul、etcd、nacos 都能接）
- protobuf 优先：proto 一份定义同时生成 gRPC + HTTP 代码（`protoc-gen-go-http`），API 契约先行
- 内置 wire 依赖注入 + 内置 OpenTelemetry（trace/metrics/log 官方组件齐全）
- 借鉴 Google、Go Micro、go-kratos 等设计，目录规范（api/cmd/internal/pkg），大厂（B站）生产验证
- 中文文档齐全、社区活跃
- 不强绑定 ORM、不强制特定数据库方案，gorm/ent 自由选

不足：
- 只给底座不给全套：sql 缓存、限流熔断、定时任务、代码生成器都要自己配/自己找，起步成本高于 go-zero
- 重度依赖 protoc + 一堆插件，改一行 proto 要跑生成链，对新手繁琐
- 约定比 go-zero 少 → 团队水平不同写出来风格差异大，容易写乱
- 相比 go-zero，在中小团队的实践案例/轮子少一些

### 9.3 go-zero 好处 / 不足

好处：
- 开箱即用：`goctl` 一条命令生成 api / rpc / model 全套代码，交付快
- 运行时库丰富：自适应降载、熔断、限流、p2p/ewma 负载均衡、内置 sqlx + 自动缓存、mr 并发库、定时任务
- `.api` DSL 描述接口很轻，不用先学 protobuf 也能跑 HTTP 服务
- 社区大、中文文档好、微众银行生产验证、适合中小团队快速上线

不足：
- 侵入性较强：代码风格强绑定 goctl 生成物和 `.api` DSL，想深度定制或脱离生成器别扭
- 生成代码多，升级 goctl 版本可能遇到生成代码不兼容
- 扩展灵活性不如 kratos（想接外部 registry/自定义协议要适配它内部约定较多）
- proto/gRPC 生态是后补的（zrpc），复杂多协议场景不如 kratos 原生
- 偏"业务快速交付"，学框架设计思想时容易被生成物遮住底层

### 9.4 怎么选 / 与本项目的关系

| 场景 | 推荐 |
|---|---|
| 快速交付业务、团队小、想少造轮子 | go-zero |
| 大中台、要灵活扩展、API 契约先行、云原生可观测 | Kratos |
| 学习微服务底层原理 | 读本项目 `gmicro`：它就是把 kratos/go-zero 的核心套路（app 生命周期、registry、selector、middleware、拦截器）用 gin+gRPC 手写了一遍 |

这个课程选择自研 gmicro 的立场（见 7.2）说明：**框架都是同一套套路，看懂 gmicro 后，kratos 和 go-zero 都只是"换皮"**。学完这套再看两者源码，重点看它们的 registry、selector、middleware、代码生成器四个模块。

---

## 10. 推荐推进顺序（总结）

1. 起 4 个中间件（MySQL / Redis / Consul / Nacos）
2. 抄 Nacos 缓存配置 → 改 IP → 跑通 user_srv + user-web（电子书 06~07）
3. 按 08~11 推进 goods / inventory / order
4. 按 12~15 补 ES、链路追踪、限流、网关
5. 进第 4 阶段读 `mxshop/`：先读 `gmicro/app`（生命周期）→ `gmicro/server`（中间件/拦截器）→ 任选 `app/user/srv`（四层结构 + wire）→ `app/order/srv`（DTM）

---

## 11. 现代化迁移注意点（基于 2026 年最新生态写新项目时）

> 整理时间：2026-12-24。现状：Go 已到 1.26/1.27 线；gin 一直在维护（v1.9/1.10）；真正停更的是课程用的外围包。

### 11.1 已停维护 / 改名，必须换的包

| 课程里的旧包 | 现状 | 换成 | 换时注意的 API 变化 |
|---|---|---|---|
| `dgrijalva/jwt-go` | 停更，有 CVE-2020-26160 | `golang-jwt/jwt/v5` | `StandardClaims` 废弃 → `jwt.RegisteredClaims`；过期判断改 `errors.Is(err, jwt.ErrTokenExpired)` |
| `satori/go.uuid` | 停更 | `google/uuid` | 基本同名同用 |
| `opentracing/opentracing-go` + `uber/jaeger-client-go` + `grpc-opentracing` | OpenTracing 已归档，Jaeger 客户端停更 | `go.opentelemetry.io/otel` + `otelgin` + `otelgrpc` + `otlptracehttp` | 自动埋点，不用手写 tracing 中间件；Jaeger 现在收 OTLP 协议（4318/4317 端口） |
| `go-redis/redis/v8` | 已迁仓库 | `github.com/redis/go-redis/v9` | `ZAdd` 变值参、`SetNX` 参数顺序等有出入，编译报错逐个改 |
| `nacos-group/nacos-sdk-go` | v1 停更 | `nacos-sdk-go/v2` | 客户端构造 API 变了（`clients.NewConfigClient` + `constant.ClientConfig`） |
| `olivere/elastic/v7` | 归档停更 | `elastic/go-elasticsearch/v8`（配 ES8） | 强类型 API，写法完全不同，需重学 |
| `pkg/errors` | 归档 | 标准库 `errors` | `%w` 包装、`errors.Is/As`、Go 1.20+ 的 `errors.Join` 替代 `Wrap` |
| `alibaba-cloud-sdk-go` | 老 SDK 不再主推 | `alibabacloud-go/*` 系列 | OpenAPI 门户生成的新 SDK，风格不同（可先不换，不影响学习） |
| grpc-go（旧版 1.35/1.50） | 一直在更 | grpc-go 1.6x+ | `grpc.DialContext`/`WithBlock`/`WithInsecure` 已弃用 → `grpc.NewClient` + `insecure.NewCredentials()` |

**仍然维护、可以放心用的**：gin、validator/v10、zap、viper、gorm、wire、protobuf、consul/api、base64Captcha、gin-jwt、dtm。不需要为了"新"去换 gin。

### 11.2 Go 新版本（1.22 → 1.26）语言层写法坑

1. **for 循环变量语义变了**（1.22 起每轮是新变量）：旧代码 `go func(v int){...}(v)` 的传参可删；反过来，旧代码依赖"闭包共享最后一轮值"的 bug 写法在新版会"变对"，别照抄旧写法
2. **1.21+ 进标准库**：`min/max/clear` 内置、`slices`/`maps` 包（不用再 import `golang.org/x/exp`）、`log/slog` 结构化日志可选
3. **Go 1.24+ 用 `go.mod` 的 `tool` 指令管理工具依赖**（`go get -tool`），替代老的 `tools.go`
4. **错误比较用 `errors.Is/As`**，别用 `==`（gorm 的 `ErrRecordNotFound` 是典型）
5. **context 规范**：ctx 传函数第一参、别塞进 struct、别到处 `context.TODO()`；优雅退出用 `signal.NotifyContext`
6. **随机数分两种**：验证码/token 用 `crypto/rand`；`rand.Seed` 全局写法已弃用（1.20 起自动 seed，项目 `cmd/*/main.go` 里那句已过时）
7. **`io/ioutil` 废弃** → `os.ReadFile/os.WriteFile/io.ReadAll`；`interface{}` → `any`
8. **goroutine 事故高发点**：`defer` 放循环里会堆积；`map` 并发读写直接 panic（加 `sync.Mutex`）；goroutine 泄漏（用 `errgroup` + ctx 超时收口）
9. **依赖漏洞扫描**：Go 官方工具 `govulncheck`；`golangci-lint` 新版 + `go test -race`

### 11.3 这个项目旧代码里"照抄必踩"的坑（真 bug 级别）

1. **`Router.Run()` 把优雅退出代码堵死了**：`mxshop-api/user-web/main.go` 里 `Router.Run` 阻塞到进程结束，后面的 `signal.Notify` 永远执行不到。正确写法：
   ```go
   srv := &http.Server{Addr: ":8021", Handler: r, ReadHeaderTimeout: 5 * time.Second}
   go srv.ListenAndServe()
   <-ctx.Done()
   srv.Shutdown(shutdownCtx)
   ```
   （`http.Server` 默认没超时，生产必须设读/写/空闲超时）
2. **`*gin.Context` 不能带进 goroutine**：要异步用必须 `c.Copy()`，否则数据竞争
3. **密钥全部硬编码在仓库**：阿里云 key、JWT key、数据库密码明文躺在 yaml 里。新项目用环境变量或 `.env`（进 `.gitignore`）
4. **密码哈希**：`go-password-encoder`（PBKDF2）不算错，新写推荐 `golang.org/x/crypto/bcrypt` 或 argon2（注意 bcrypt 72 字节上限）
5. **gorm 防注入**：一律 `Where("name = ?", name)` 参数化，别 `fmt.Sprintf` 拼 SQL；`AutoMigrate` 只在开发用
6. **CORS**：`AllowOrigins: "*"` + `AllowCredentials: true` 是经典错误组合
7. **日志脱敏**：旧代码 `zap.S().Info(global.ServerConfig)` 会把整个配置（含密码/key）打进日志
8. **分布式锁要带 TTL**：`inventory_srv` 的 redsync 用法注意锁超时和 `Unlock` 检查
9. **module 名**：`mxshop`、`mxshop-api` 这种裸名改成 `github.com/你的名字/xxx` 才能 `go get` 引用

### 11.4 新项目起手式（最小清单）

```
go 1.25+（当前线 1.26/1.27）
gin v1.10 + validator/v10 + zap（或 slog）
gorm v1.30 + mysql driver v1.6
redis/go-redis/v9
golang-jwt/jwt/v5 + google/uuid + golang.org/x/crypto
otel + otelgin + otelgrpc + otlptracehttp（Jaeger 用 OTLP）
wire v0.7（或直接手写构造函数）
consul/api 或 etcd/client/v3
govulncheck + golangci-lint
```

做法建议：**别一次性全升**。先 `go list -m -u all` 看哪些有新版，再 `govulncheck ./...` 看哪些有漏洞，**一个包一个包换、换完立刻编译+跑通**；只是学习复刻的话，旧版原样跑 + 新项目里用新包写同一套业务，是学得最快的路子。
