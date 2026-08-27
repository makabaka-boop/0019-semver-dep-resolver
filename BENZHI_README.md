这是一个使用 Go 开发的组件版本注册与语义化依赖解析 API 服务。

# 组件版本注册与依赖解析服务

本项目面向内部研发团队，帮助发布工程师维护组件、版本及依赖约束，并为服务端开发者和 CI 流水线解析出无冲突、可复现的版本锁定集合。服务使用 PostgreSQL 持久化数据，启动时自动创建所需表和索引。

## 主要能力

- 创建、查询和分页列出组件，校验组件名称并保证全局唯一。
- 发布和查询严格 SemVer 版本，登记或替换版本依赖。
- 支持 `>=`、`<=`、`>`、`<`、`=`、`^`、`~`、`||` 以及 `*`、`x`、`1.2.*` 等约束写法。
- 选择满足全部约束的最高可用版本，并返回依赖冲突候选或循环依赖路径。
- 支持组件废弃以及版本 `published → deprecated → yanked`、`yanked → deprecated` 生命周期流转；解析时排除 yanked 版本并为 deprecated 版本生成警告。
- 保存解析快照并导出锁文件，查询反向依赖、依赖图、变更时间线及版本依赖差异。
- 启动后台一致性巡检，立即扫描一次，此后每分钟扫描失效依赖并记录日志。

## 技术要求

- Go 1.22 或兼容版本
- PostgreSQL 16（本地使用其他受支持版本时也应具备创建表和索引权限）
- Docker（仅在使用 Compose、构建镜像或执行完整冒烟测试时需要）
- `curl`（仅冒烟测试需要）

项目 Go 模块名为 `semver-dep-resolver`，主要直接依赖是 `github.com/jackc/pgx/v5`。

## 配置

服务读取以下环境变量：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `ADDR` | `:8080` | HTTP 监听地址 |
| `DATABASE_URL` | `postgres://postgres:postgres@localhost:5432/semver?sslmode=disable` | PostgreSQL 连接串 |

## 构建

在项目根目录执行：

```sh
go mod download
go build ./...
```

如需生成独立服务程序，可执行：

```sh
mkdir -p bin
go build -o bin/server ./cmd/server
```

## 本地运行

先启动项目提供的 PostgreSQL 服务：

```sh
docker compose up -d db
```

`docker-compose.yml` 会在本机 `5432` 端口启动数据库 `semver`，用户名和密码均为 `postgres`，与程序默认连接串一致。数据库就绪后运行：

```sh
go run ./cmd/server
```

也可以运行已构建的程序：

```sh
./bin/server
```

使用其他数据库或端口时显式设置环境变量，例如：

```sh
export DATABASE_URL='postgres://app:secret@127.0.0.1:5432/semver?sslmode=disable'
export ADDR=':9090'
go run ./cmd/server
```

服务启动时会先连接数据库并执行内置迁移；数据库不可达或迁移失败时，进程会直接退出。默认地址下可用以下命令检查服务：

```sh
curl -fsS http://localhost:8080/healthz
```

正常响应示例：

```json
{"db":"ok","status":"ok"}
```

本地使用结束后可停止数据库：

```sh
docker compose down
```

## 测试

运行全部 Go 测试：

```sh
go test -count=1 ./...
```

测试覆盖 SemVer 解析与比较、约束匹配、最高版本选择、无解冲突、循环依赖、yanked 版本排除、业务校验以及 HTTP 错误映射等核心逻辑。

完整冒烟测试需要本机已启动 Docker，并确保 `15432` 端口和待使用的 HTTP 端口空闲：

```sh
bash scripts/smoke_test.sh
```

脚本会创建一次性 PostgreSQL 16 容器，将服务构建到临时目录并启动，然后依次验证健康检查、组件创建、版本发布、依赖解析、快照和锁文件、变更记录、反向依赖及版本生命周期。脚本通过 `trap` 停止服务、删除数据库容器并清理临时目录。

HTTP 端口默认为 `8080`，可在执行时覆盖：

```sh
PORT=9090 bash scripts/smoke_test.sh
```

## Docker 镜像

生产用 `Dockerfile` 采用多阶段构建，最终镜像只包含 Alpine 运行环境和静态编译的服务程序，并暴露 `8080` 端口。

构建并加载当前架构的本地镜像：

```sh
docker buildx build --load --platform linux/amd64 -t semver-dep-resolver:latest .
```

将平台改为 `linux/arm64` 可构建 ARM64 镜像。要一次构建并发布双架构镜像，需要使用可推送的镜像名称：

```sh
docker buildx build --platform linux/amd64,linux/arm64 -t registry.example.com/semver-dep-resolver:latest --push .
```

运行生产镜像时需要让容器能够访问 PostgreSQL，并传入相应连接串：

```sh
docker run --rm -p 8080:8080 \
  -e DATABASE_URL='postgres://postgres:postgres@host.docker.internal:5432/semver?sslmode=disable' \
  semver-dep-resolver:latest
```

仓库还提供保留完整 Go 工具链的 `benzhi.Dockerfile`。辅助脚本默认构建 `linux/amd64`，也接受 `linux/arm64`：

```sh
./build_benzhi_docker.sh semver-dep-resolver-dev linux/amd64
docker run --rm -it semver-dep-resolver-dev:latest
```

进入该开发镜像后可执行 `go build ./...` 和 `go test ./...`。

## API 概览

所有业务接口均使用 JSON。创建、发布和解析的常用接口如下：

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/healthz` | 检查服务与数据库连通性 |
| `POST` | `/v1/components` | 创建组件 |
| `GET` | `/v1/components?limit=&offset=` | 分页列出组件 |
| `GET` | `/v1/components/{name}` | 查询组件 |
| `POST` | `/v1/components/{name}/deprecate` | 废弃组件 |
| `POST` | `/v1/components/{name}/versions` | 发布版本，可同时登记依赖 |
| `GET` | `/v1/components/{name}/versions` | 列出组件版本 |
| `GET` | `/v1/components/{name}/versions/{version}` | 查询指定版本 |
| `POST` | `/v1/components/{name}/versions/{version}/dependencies` | 登记或替换依赖 |
| `POST` | `/v1/components/{name}/versions/{version}/deprecate` | 废弃版本 |
| `POST` | `/v1/components/{name}/versions/{version}/yank` | 撤回 deprecated 版本 |
| `POST` | `/v1/components/{name}/versions/{version}/unyank` | 将 yanked 版本恢复为 deprecated |
| `GET` | `/v1/components/{name}/versions/{version}/diff?against={version}` | 比较两个版本的依赖 |
| `GET` | `/v1/components/{name}/dependents?max_depth=` | 查询反向依赖 |
| `GET` | `/v1/components/{name}/graph` | 导出依赖图 |
| `POST` | `/v1/resolve` | 解析依赖集合 |
| `POST` | `/v1/resolve/snapshots` | 解析并保存快照 |
| `GET` | `/v1/snapshots/{id}` | 查询快照 |
| `GET` | `/v1/snapshots/{id}/lockfile` | 导出快照锁文件 |
| `GET` | `/v1/changelogs?entity_type=&entity_id=&action=&actor=&limit=&offset=` | 筛选并分页查询变更记录 |
| `GET` | `/v1/changelogs/{id}/diff` | 与同一实体的上一条变更记录比较 |

统一错误响应格式为：

```json
{"error":{"code":"NOT_FOUND","message":"component not found","details":null}}
```

主要错误码与 HTTP 状态对应关系为：`INVALID_ARGUMENT` 对应 400、`NOT_FOUND` 对应 404、`CONFLICT` 和 `UNRESOLVABLE` 对应 409、`CYCLE_DETECTED` 对应 422、`INTERNAL` 对应 500。

## 快速调用示例

以下流程创建组件 `a` 和 `b`，发布 `b@1.5.0`，再发布依赖 `b >=1.0.0 <2.0.0` 的 `a@1.0.0` 并进行解析：

```sh
curl -fsS -X POST http://localhost:8080/v1/components \
  -H 'Content-Type: application/json' \
  -d '{"name":"a","owner":"eng","description":"example component"}'

curl -fsS -X POST http://localhost:8080/v1/components \
  -H 'Content-Type: application/json' \
  -d '{"name":"b","owner":"eng","description":"example dependency"}'

curl -fsS -X POST http://localhost:8080/v1/components/b/versions \
  -H 'Content-Type: application/json' \
  -d '{"version":"1.5.0","published_by":"eng"}'

curl -fsS -X POST http://localhost:8080/v1/components/a/versions \
  -H 'Content-Type: application/json' \
  -d '{"version":"1.0.0","published_by":"eng","dependencies":[{"component":"b","constraint":">=1.0.0 <2.0.0"}]}'

curl -fsS -X POST http://localhost:8080/v1/resolve \
  -H 'Content-Type: application/json' \
  -d '{"requirements":[{"component":"a","constraint":">=1.0.0"}]}'
```

成功解析时，响应的 `resolved` 数组会锁定 `a@1.0.0` 和 `b@1.5.0`；无解时返回冲突组件、约束和候选版本，存在依赖环时返回环路径。

## 项目结构

```text
cmd/server           服务启动入口与优雅关闭
internal/config      环境变量配置
internal/semver      SemVer 解析、比较和规范化
internal/constraint  约束解析与匹配
internal/model       领域模型、请求和响应结构
internal/store       PostgreSQL 数据访问、快照、图和一致性查询
internal/resolver    版本选择、冲突收集与循环检测
internal/service     业务校验、事务编排和生命周期管理
internal/httpapi     HTTP 路由、处理器与错误映射
internal/migrate     启动时执行的数据库迁移
internal/worker      周期性一致性巡检
scripts              完整冒烟测试脚本
```
