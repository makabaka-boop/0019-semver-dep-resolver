# 组件版本注册与依赖解析服务

面向内部研发团队的组件版本注册与依赖解析服务。发布工程师在此维护组件、版本与
依赖约束，服务端开发者与 CI 流水线提交需求清单并获得无冲突的锁定版本集合。

- 语言：Go
- 持久化：PostgreSQL（pgxpool 连接池，启动时执行嵌入式 SQL 迁移）
- 版本：严格 SemVer 语义化版本
- 约束：比较符（`>=` `<=` `>` `<` `=` `^` `~`）、并集区间（`||`）、通配符（`*` `x` `1.2.*`）
- 核心能力：版本比较、依赖解析、循环依赖检测、冲突组件与候选区间

## 服务端口

服务监听 **8080** 端口（可用环境变量 `ADDR` 覆盖，默认为 `:8080`）。

## 快速开始

```sh
# 配置数据库连接
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/semver?sslmode=disable"

# 构建并运行
go build -o bin/server ./cmd/server
./bin/server
```

## API 概览

| 方法 | 路径 | 说明 |
|------|------|------|
| GET  | `/healthz` | 健康检查与 DB 连通性 |
| POST | `/v1/components` | 创建组件（201；400 包名非法；409 重名） |
| GET  | `/v1/components` | 分页列表 |
| GET  | `/v1/components/{name}` | 组件详情（404 不存在） |
| POST | `/v1/components/{name}/deprecate` | 废弃组件（废弃后禁止发布新版本） |
| POST | `/v1/components/{name}/versions` | 发布版本（可带依赖清单） |
| GET  | `/v1/components/{name}/versions` | 组件版本列表 |
| GET  | `/v1/components/{name}/versions/{version}` | 版本详情 |
| POST | `/v1/components/{name}/versions/{version}/dependencies` | 登记/替换依赖 |
| POST | `/v1/components/{name}/versions/{version}/deprecate` | 废弃版本（published → deprecated） |
| POST | `/v1/components/{name}/versions/{version}/yank` | 撤回版本（deprecated → yanked，解析排除） |
| POST | `/v1/components/{name}/versions/{version}/unyank` | 撤销误撤（yanked → deprecated） |
| GET  | `/v1/components/{name}/versions/{version}/diff?against=` | 两次发布依赖差异 |
| GET  | `/v1/components/{name}/dependents` | 反向依赖（递归 CTE，深度限制） |
| GET  | `/v1/components/{name}/graph` | 依赖图导出 |
| POST | `/v1/resolve` | 依赖解析（200 resolved；409 conflicts；422 cycles） |
| POST | `/v1/resolve/snapshots` | 解析快照持久化（CI 复现） |
| GET  | `/v1/snapshots/{id}` | 查询快照 |
| GET  | `/v1/snapshots/{id}/lockfile` | 导出锁文件 |
| GET  | `/v1/changelogs` | 变更时间线分页过滤 |
| GET  | `/v1/changelogs/{id}/diff` | 相邻变更差异对比 |

统一错误信封：

```json
{"error":{"code":"NOT_FOUND","message":"...","details":null}}
```

错误码与 HTTP 映射：`INVALID_ARGUMENT`→400、`NOT_FOUND`→404、`CONFLICT`→409、
`UNRESOLVABLE`→409、`CYCLE_DETECTED`→422、`INTERNAL`→500。

## 验收示例

```sh
# 创建组件 A、B
curl -X POST localhost:8080/v1/components -d '{"name":"a","owner":"eng"}'
curl -X POST localhost:8080/v1/components -d '{"name":"b","owner":"eng"}'

# 发布 B 1.5.0
curl -X POST localhost:8080/v1/components/b/versions \
  -d '{"version":"1.5.0","published_by":"eng"}'

# 发布 A 1.0.0，依赖 B >=1.0.0 <2.0.0
curl -X POST localhost:8080/v1/components/a/versions \
  -d '{"version":"1.0.0","published_by":"eng","dependencies":[{"component":"b","constraint":">=1.0.0 <2.0.0"}]}'

# 解析 A -> 得到 A 1.0.0 与 B 1.5.0
curl -X POST localhost:8080/v1/resolve \
  -d '{"requirements":[{"component":"a","constraint":">=1.0.0"}]}'
```

## 测试

```sh
go test -count=1 ./...
```

覆盖：semver 解析/比较/边界/prerelease、约束比较符/通配符/并集/区间/非法语法、
resolver 单候选/多候选最大版本/冲突候选区间/循环依赖/yanked 排除、
publish 包名校验、http 错误映射。

## 冒烟测试

```sh
scripts/smoke_test.sh
```

脚本会启动一次性 PostgreSQL 容器、真实构建并运行服务、请求健康检查、创建组件、
发布版本、执行解析并断言成功，最后通过 `trap` 清理进程与临时数据。

## Dockerfile

多阶段构建，通过 `TARGETOS`/`TARGETARCH` 同时兼容 `linux/arm64` 与 `linux/amd64`，
`EXPOSE 8080`。

```sh
docker build --platform linux/arm64,linux/amd64 -t semver-dep-resolver .
```

数据库容器可参考 `docker-compose.yml`（仅提供 PostgreSQL 依赖，主体服务以 Dockerfile 为准）。

## 目录结构

```
cmd/server           启动入口
internal/config      配置加载
internal/semver      SemVer 解析、比较、规范化
internal/constraint  约束 AST、解析、匹配
internal/model       纯数据结构与枚举
internal/store       PostgreSQL 访问（组件/版本/依赖/变更/快照/图查询）
internal/resolver    解析算法、版本选择、环检测、冲突候选区间
internal/service     用例编排、业务校验、变更记录、生命周期、快照
internal/httpapi     路由、handler、参数绑定、错误映射
internal/migrate     SQL 迁移
internal/worker      后台一致性巡检任务
```

## 后台一致性巡检

服务启动时会拉起一个后台巡检工作者（`internal/worker`），周期性扫描
存量数据：`deprecated` 组件是否仍被活跃版本依赖、`yanked` 版本是否残留
失效依赖边，并将发现写入日志。巡检随进程生命周期运行，不影响主请求链路。
