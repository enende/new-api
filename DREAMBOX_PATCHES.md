# Dreambox NewAPI 定制补丁说明

状态：现役旧正式服兼容补丁。这里记录的是源码定制，不是 NewAPI 插件。

## 当前补丁

- 官方基线：NewAPI `v0.13.2`，提交 `bee339d279ccecbf8c8a89e14ddbbd902f78bd5d`。
- Dreambox 运行补丁：`d829b31125585d76d9d189c7a6d03d1881b88888`。
- 专用接口：`POST /api/internal/dreambox/native-recharge/redeem`。
- 用途：让 NewAPI 在自己的事务内按冻结用户和额度核销发卡网原码；独立充值 sidecar 不再依赖用户 access token/cookie，也不直接写 NewAPI 数据库。
- 数据边界：不增加数据库表或迁移，不改变公开 `/api/user/topup`。

## 升级硬门禁

任何 NewAPI 版本升级、安全更新、镜像替换、Compose `pull/up` 或灾备恢复，都不得直接用官方镜像或 `latest` 覆盖当前 Dreambox 镜像。升级前必须对本补丁做以下三选一判断：

1. **保留**：官方新版本仍没有等价的服务端指定用户兑换能力；把本补丁迁移到固定的新官方版本。
2. **替换**：官方已经提供满足同等用户、额度、事务、幂等和鉴权边界的接口；先改 sidecar 并完成验证，再退休本补丁。
3. **退休**：旧正式服“发卡网原码 -> NewAPI 额度”兼容链已经正式下线；确认无运行流量和回滚依赖后再删除补丁。

不能因为补丁可以无冲突 cherry-pick 就直接上线，也不能因为官方镜像能启动就认定业务兼容。

## 每次升级必须重新验证

- 专用密钥缺失或不足 32 字符时接口保持关闭。
- HMAC 时间窗、nonce 防重放和原始请求体签名契约不变。
- 错用户、错额度、已过期、已停用或已被他人使用的码不修改任何额度。
- 同码、同用户、同额度重试只返回原收据，不二次加额或写第二条充值日志。
- sidecar 仍不发送用户 token、cookie 或 `New-Api-User`，也没有 NewAPI 数据库写入兜底。
- Dreambox 订单仍只在 NewAPI 收据的用户和额度与冻结事实完全匹配后完成。
- 固定版本专项测试、真实跨进程临时数据库联调、`linux/amd64` 镜像构建和无写入容器 smoke 全部通过。

正式切换时还必须保留旧镜像 ID、数据库挂载和配置回滚点，并在充值创建和自动同步关闭时先完成健康检查。任何真实订单、额度或恢复开关继续单独授权。

## 相关入口

- sidecar 部署与回滚：`Dreambox-控制台-legacy-settlement-hotfix/docs/runbooks/newapi-server-settlement-hotfix.md`
- 当前线上状态：`Dreambox工程总控/70-线上热修/STATUS.md`
- 长期升级规则：`/Users/qiqi/Desktop/知识库/Dreambox-知识库/60-发布与运维/NewAPI定制补丁升级防覆盖门禁.md`

不得在本文、Git 或报告中记录生产密钥、完整卡密、用户 token/cookie 或正式数据库内容。
