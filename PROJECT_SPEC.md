01｜【Go项目】组件版本注册与依赖解析服务
请从零实现一套面向内部研发团队的组件版本注册与依赖解析服务，帮助发布工程师维护组件、版本和依赖约束，帮助服务端开发者解析出无冲突的依赖集合。后端使用 Go 编写，持久化选用 PostgreSQL；版本遵循 SemVer 语义化版本，约束支持比较符、并集区间和通配符，核心逻辑需完成版本比较、依赖解析与循环依赖检测。发布版本时须校验版本号格式、约束语法、包名规则、依赖目标存在性与版本唯一性，并把每次发布操作以变更时间线留存，支持追溯历史。核心接口包括组件与版本查询/发布、依赖约束登记、依赖解析及健康检查，服务监听 8080 端口。当约束无解时需返回冲突组件与候选区间；如需独立数据库容器可附带 docker-compose.yml，但主体服务仍以 Dockerfile 为准。请提供独立 Dockerfile，同时构建 linux/arm64 与 linux/amd64 镜像并 EXPOSE 8080；提供 scripts/smoke_test.sh 真实启动服务、请求健康检查并确认成功，用 trap 清理进程和临时数据。关键测试覆盖版本比较、约束匹配、解析冲突与环检测。 验收规模：非测试 Go 源码严格大于 2000 且小于 5000 行、非测试 .go 文件严格大于 20 且小于 50 个。

详细项目文档：
一、业务目标与真实使用者
本服务面向内部研发团队，提供组件版本注册、依赖约束登记与无冲突依赖解析。核心目标是把发布与消费依赖的流程标准化、可追溯、可复现。真实使用者分三类：
1. 发布工程师：创建组件、发布 SemVer 版本、登记该版本的依赖约束、查看变更时间线、废弃或撤回版本。
2. 服务端开发者与 CI 流水线：提交组件需求清单并调用解析接口，获取可安装的无冲突版本集合；冲突时获得冲突组件与候选区间；需要复现时导出锁文件快照。
3. 平台/安全/审计人员：通过健康检查确认可用性，通过变更时间线审计谁在何时改了什么。

二、核心业务闭环
1. 发布工程师创建组件，包名通过规则校验且全局唯一。
2. 发布版本：校验 SemVer 格式、版本在组件内唯一；校验依赖目标组件存在、约束语法合法、无自依赖。
3. 登记依赖约束，约束支持比较符、并集区间、通配符。
4. 消费方提交解析请求，服务按需选择满足所有约束的最大版本，做循环依赖检测。
5. 有解返回锁定版本集合；无解返回冲突组件、候选区间与原因；有环返回环路径。
6. 每次发布、登记、状态变更都写入变更时间线，支持追溯与差异对比。

三、实体字段与关系
组件 Component：id、name（唯一，包名规则）、owner、description、status（active/deprecated）、created_at、updated_at。
版本 Version：id、component_id、version（SemVer 字符串）、status（published/deprecated/yanked）、published_by、created_at；唯一约束 (component_id, version)。
依赖 Dependency：id、version_id（来源版本）、target_component_id（目标组件）、constraint（表达式字符串）、created_at；唯一约束 (version_id, target_component_id)。
变更 Changelog：id、entity_type、entity_id、action、actor、payload（JSONB 前后值）、created_at。
解析快照 Snapshot（第一次扩写）：id、request_hash、payload（锁定集合与告警，JSONB）、created_at。
关系：Component 1—N Version；Version 1—N Dependency；Dependency N—1 Component；Changelog 与 Snapshot 为独立记录，不参与解析主链路。

四、状态流转与约束
组件：active → deprecated；deprecated 后禁止发布新版本。
版本：published → deprecated → yanked；yanked → deprecated（撤销误撤）；yanked 版本默认不参与解析，deprecated 可参与解析但响应携带 warning。
校验约束：包名满足小写字母/数字/中划线/下划线且长度受限；SemVer 严格按 major.minor.patch[-prerelease][+build]；同组件版本唯一；依赖目标必须存在；约束语法必须可解析；禁止版本自依赖；解析时检测依赖环并返回环路径；yanked 排除、deprecated 告警。

五、API 输入输出与错误语义
基础：8080 端口、JSON、REST 风格；统一错误信封 {「error」:{「code」,「message」,「details」}}。错误码与 HTTP 映射：INVALID_ARGUMENT→400，NOT_FOUND→404，CONFLICT→409，UNRESOLVABLE→409（冲突无解），CYCLE_DETECTED→422，INTERNAL→500。
核心接口：GET /healthz → 200 健康状态与 DB 连通性；POST /v1/components → 创建组件，400 包名非法、409 重名、201 成功；GET /v1/components → 分页列表；GET /v1/components/{name} → 详情，404 不存在；POST /v1/components/{name}/versions → 发布版本（可带依赖清单），400 版本或约束非法、404 组件或目标不存在、409 版本重复或依赖重复、422 自依赖；GET /v1/components/{name}/versions 与 /versions/{version} → 查询，404 不存在；POST /v1/components/{name}/versions/{version}/dependencies → 登记或替换依赖，校验同上；POST /v1/resolve → 解析，200 返回 resolved 与 warnings，409 返回 conflicts（组件、约束、候选区间、原因），422 返回 cycles。
第一次扩写新增接口：版本 deprecate/yank/unyank；POST /v1/resolve/snapshots 与 GET /v1/snapshots/{id}、/lockfile；GET /v1/components/{name}/dependents 与 /graph；GET /v1/changelogs 分页过滤与 diff。

六、持久化与变更留存
PostgreSQL 持久化，DATABASE_URL 配置，pgxpool 连接池；embedded SQL 迁移随启动执行，另可提供独立迁移命令。发布版本在一个事务内完成 version 插入、dependencies 插入、changelog 写入，保证原子性。唯一索引兜底并发冲突，映射为 409。Changelog 以 JSONB 保存操作前后值，关键操作（创建组件、发布版本、登记依赖、状态变更）全部留存；第一次扩写提供查询与差异接口实现可追溯。

七、模块边界
依赖方向单向：cmd/server → internal/config → httpapi → service → {store, resolver} → {model, constraint, semver}；migrate 被启动路径调用。
internal/semver：解析、比较、规范化、prerelease 优先级。
internal/constraint：约束 AST、解析、比较符/通配符/并集区间匹配与归一化。
internal/model：纯数据结构与枚举。
internal/store：PostgreSQL 访问，按聚合拆文件（组件/版本、依赖、变更、快照、图查询），仅做持久化。
internal/resolver：解析算法、版本选择、环检测、冲突与候选区间收集。
internal/service：用例编排、业务校验、事务边界、变更记录。
internal/httpapi：路由、中间件、handler、参数绑定、错误映射。
internal/migrate：SQL 迁移。
第一次扩写新增 internal/worker：启动时起的后台一致性巡检，被启动路径真实调用。

八、关键测试
测试代码不计入规模。覆盖：semver 解析/比较/边界/prerelease；constraint 比较符/通配符/并集/区间/非法语法；resolver 单候选、多候选最大版本、无解冲突与候选区间、循环依赖、yanked 排除、deprecated 告警；publish 校验规则表驱动、版本重复、目标不存在、自依赖、changelog 写入；http handler 集成（httptest）；store 唯一约束冲突映射。

九、启动冒烟与验收场景
启动冒烟：Dockerfile 多阶段构建，支持 linux/arm64 与 linux/amd64，EXPOSE 8080；scripts/smoke_test.sh 真实启动服务、curl /healthz 断言 200、创建组件、发布版本、解析并确认成功，用 trap 清理进程与临时数据。
验收场景：发布 A 1.0.0 依赖 B 「>=1.0.0 <2.0.0」；发布 B 1.5.0；解析 A → 得到 A 1.0.0 与 B 1.5.0；发布 B 2.0.0 后同时要求 B>=2 与 A 的 B<2 → 409 冲突组件 B 与候选区间；构造 A→B、B→A 环 → 422 环路径；重复发布 A 1.0.0 → 409；查询变更时间线看到全部操作。

十、两阶段实施计划
初始核心版本（阶段一）：目标约 1800~2000 行非测试 Go 有效代码、22 个生产 .go 文件，落在 1600~2200 行、18~24 个文件区间。包含：SemVer 解析比较、约束解析匹配、组件/版本/依赖发布与查询、解析器（环检测+冲突候选区间）、PostgreSQL 迁移与仓库、变更时间线写入、健康检查、HTTP 路由与错误映射、Dockerfile 与 smoke_test.sh。阶段一不包含生命周期状态变更、快照锁文件、反向依赖图、changelog 查询、后台任务，避免为凑规模堆代码。
第一次业务扩写（阶段二）：在阶段一基础上新增真实业务能力，扩写后目标约 3200 行、34 个生产 .go 文件，落在 2600~3800 行、28~40 个文件区间，并满足最终验收「非测试 Go 源码严格大于 2000 且小于 5000 行、非测试 .go 文件严格大于 20 且小于 50 个」。新增能力均为真实调用：1) 版本生命周期 deprecate/yank/unyank 与解析排除/告警；2) 解析快照持久化与锁文件导出，供 CI 复现；3) 反向依赖与依赖图查询（递归 CTE，深度限制）；4) 变更时间线分页过滤与两次发布依赖差异；5) 后台一致性巡检任务（孤儿依赖/缺失目标扫描），由启动路径拉起。

十一、工程质量约束
所有生产代码必须被 API、业务服务、后台任务或启动路径真实调用；禁止复制粘贴、空实现、无调用模块、无意义包装与其他死代码；规模只统计非测试生产 .go 有效代码，前端、测试、vendor、空行、纯注释均不计入；不通过一句话需求加行数指标凑代码，文件按职责拆分或合并。

代码质量与规模约束：不得用重复代码、死代码、空实现、无调用模块或无意义包装凑行数；每个生产文件、类型和函数都必须服务于文档中的真实业务路径，并由 API、业务服务、后台任务或启动流程实际使用。

本阶段最终提醒：只实现初始核心版本并按上面的初始规模分多轮、小批量写文件；不要尝试在单次响应中输出整个项目，最终交付规模留到第一次业务扩写。

十二、实现状态
阶段一（初始核心版本）：已完成。
阶段二（第一次业务扩写）：已完成，覆盖：
1. 版本生命周期 deprecate/yank/unyank 与解析排除/告警（published→deprecated→yanked，yanked→deprecated 撤销误撤）；
2. 解析快照持久化（request_hash 去重幂等）与锁文件导出；
3. 反向依赖（递归 CTE、深度限制）与依赖图导出；
4. 变更时间线分页过滤（entity_type/entity_id/action/actor）与相邻变更 JSON diff、两次发布依赖差异；
5. 后台一致性巡检（孤儿/失效依赖扫描），由启动路径拉起。

落地模块：internal/worker、internal/store/{snapshot,graph,integrity}.go、
internal/service/{lifecycle,snapshot,graph,changelog}.go、
httpapi 新增 status/query handlers、snapshots 迁移表，及对应测试与冒烟扩展。
前端页面不计入规模；非测试生产 .go 文件与有效代码行数符合阶段二验收区间。
