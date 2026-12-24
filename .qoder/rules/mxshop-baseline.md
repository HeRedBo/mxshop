---
trigger: model_decision
description: 进行 mxshop 新项目重写、某个阶段（P0~P7）开发或验收、依赖选型变更时使用
---
# mxshop 重写基线

动手前先读：`docs/mxshop现代化重写指导.md`（阶段、验收标准、选型、禁止清单）、
`docs/mxshop学习梳理.md` 第 11 章（旧包→新包替换表、真 bug 坑）。

硬约束：
1. 旧仓库 mxshop-api、mxshop_srvs、mxshop 只读参考，不改；业务照旧版抄，写法按指导文档的现代栈。
2. 一次只做一个服务的一个进程（如只做 user-srv），做完按指导文档该阶段的验收标准自测。
3. 不引入禁止清单里的旧包（dgrijalva/jwt-go、satori/go.uuid、go-redis v8、
   olivere/elastic、opentracing/jaeger-client-go、pkg/errors、nacos-sdk-go v1 等）。
4. 密钥、密码、IP 一律从配置或环境变量来，不硬编码。
5. 未过本阶段验收，不进入下一阶段。