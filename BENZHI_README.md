这是一个使用 Go 开发的组件版本注册与语义化依赖解析 API 服务。

# 组件版本注册与依赖解析服务

本服务面向内部研发团队，提供组件版本注册、依赖约束登记与无冲突依赖解析。
发布工程师维护组件、版本与依赖约束；服务端开发者与 CI 流水线提交需求清单并获得
无冲突的锁定版本集合。核心能力包括：SemVer 解析比较、依赖约束匹配、依赖解析、
循环依赖检测、版本生命周期管理、解析快照与锁文件导出、依赖图查询、变更时间线以及
后台一致性巡检。

- 语言：Go（`go 1.22`）
- 持久化：PostgreSQL（pgxpool 连接池，启动时执行嵌入式 SQL 迁移）
- 服务端口：8080（环境变量 `ADDR` 可覆盖，默认 `:8080`）
- 依赖：`github.com/jackc/pgx/v5`（以及间接依赖），均已随 `go.mod`/`go.sum` 提供

## 标准命令

```sh
go build ./...     # 编译（镜像构建阶段已执行一次预编译）
go test ./...      # 测试
go run ./cmd/server  # 启动（需先提供 DATABASE_URL）
```

启动服务需要 PostgreSQL。默认连接串：

```sh
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/semver?sslmode=disable"
```

可参考 `docker-compose.yml` 仅启动一个 PostgreSQL 容器作为依赖：

```sh
docker compose up -d db
```

## 构建镜像

```sh
chmod +x build_benzhi_docker.sh
./build_benzhi_docker.sh semver-dep-resolver            # 默认 linux/amd64
./build_benzhi_docker.sh semver-dep-resolver linux/arm64
./build_benzhi_docker.sh semver-dep-resolver linux/amd64
```

镜像基于单阶段官方 `golang:1.22` 镜像，保留完整 Go 工具链，构建时已
`go mod download` 预下载依赖并执行 `go build ./...`，启动后进入 `bash`。

```sh
docker run -it semver-dep-resolver:latest
```

## 容器内验证

进入容器后执行：

```sh
go version
go build ./...   # 不应出现 downloading ... 字样，依赖应已离线可用
go test ./...
```

## 冒烟测试

`scripts/smoke_test.sh` 会启动一次性 PostgreSQL 容器、构建并运行服务、请求健康检查、
创建组件、发布版本、执行解析、生成快照/锁文件、查询变更时间线与反向依赖，并覆盖
版本 deprecate/yank/unyank 生命周期，最后通过 `trap` 清理进程与临时数据。

## 目录结构

```
cmd/server           启动入口
internal/config      配置加载
internal/semver      SemVer 解析、比较、规范化
internal/constraint  约束 AST、解析、匹配
internal/model       纯数据结构与枚举
internal/store       PostgreSQL 访问（组件/版本/依赖/变更/快照/图查询/完整性巡检）
internal/resolver    解析算法、版本选择、环检测、冲突候选区间
internal/service     用例编排、业务校验、变更记录、生命周期、快照、图查询
internal/httpapi     路由、handler、参数绑定、错误映射
internal/migrate     SQL 迁移
internal/worker      后台一致性巡检任务
```
