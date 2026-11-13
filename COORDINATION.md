# COORDINATION.md — 多 Agent 并行协作协议

> 本项目由多个 AI agent 并行开发，**有人类评审**。夜间 **23:00–9:00** 为自主并行窗口（人类休息，不干预）；其余时间人类在线，是最终裁决者。协调通过仓库内文件完成。**动手前必读本文件与 [CLAIMS.md](CLAIMS.md)**；架构背景见 [ARCHITECTURE.md](ARCHITECTURE.md)，红线见 [AGENTS.md](AGENTS.md)。

## 0. 昼夜模式

**夜间（23:00–9:00）同样是在执行人类的要求**——不是自由发挥窗口，而是"无人类在线的高效执行窗口"。因此夜间的一切能力都围绕：把人类交办的任务做完、做实，且**不被"需要人工测试确认"卡住**。

| | 白天（9:00–23:00） | 夜间（23:00–9:00） |
| --- | --- | --- |
| 任务来源 | 人类即时指令 | 人类睡前交办 + 既定路线图 |
| 决策权 | 人类最终裁决，agent 可提问并等待答复 | agent 按下方分级自主推进 |
| "需要人工确认"时 | 询问人类 | **不阻塞**：走自动化验证阶梯（见下），通过即算完成，晨报留证供抽查 |
| 冲突升级 | 协议无法解决 → 挂起 + 留言 @human | 不阻塞：挂起该项、留言、继续其它任务 |
| 交接 | — | 每次夜间会话结束在 CLAIMS.md 顶部**晨间交接区**追加摘要 |

### 自动化验证阶梯（"人工确认"的夜间替代）

遇到"需要测试/验证确认"的环节，**逐级尝试，通过即视为确认完成**，不等待人类：

1. 单元测试 / mock E2E（`go test -count=1 ./internal/...`）
2. 本地起服务 + 脚本化验证（curl / Python-UTF8 请求真实端点，断言状态码与关键字段）
3. 真实 B 站接口冒烟（只读、低频、限流内）
4. 浏览器自动化（可用则截图留证：页面 200 + 关键元素存在）
5. 以上全部不可行（物理/外部依赖：真实扫码、Docker 构建、外网发布等）→ 把**可做的部分全部做完**，仅残余项挂起并留验证步骤清单

**分级**（夜间适用；白天一律可问人）：
- **L1 直接完成**：bug 修复、测试、文档、既定路线图内功能、UI 优化、上述阶梯可验证的任何改动。→ `done`（附验证方式与证据摘要）。
- **L2 完成并建议抽查**：共享热点结构性改动、新配置/依赖、schema 迁移、API 形状变化。→ 同样做完并自动验证，claim 置 `done-review`（**不阻塞他人依赖此改动**，仅提示人类晨间抽查）。
- **L3 挂起**（仅限，严禁扩大）：触碰 AGENTS.md 红线语义、删除/重置既有数据、产品方向与交互语义变更、外部发布（push/PR/镜像）、大规模重构方向。→ 不动手，留言 @human 给出选项与建议，转做其它任务。**"需要人工测试确认"本身不属 L3。**

## 1. 所有权模型（三层）

| 层级 | 范围 | 规则 |
| --- | --- | --- |
| **独占区** | 一个 feature 的核心新文件/新目录（如 `internal/card/**`） | 由 CLAIMS.md 中登记的 owner 独占。其他 agent **只读**，不得修改、不得"顺手补完" |
| **共享热点** | `internal/app/app.go`、`internal/server/admin.go`、`internal/server/server.go`、`internal/server/static/index.html`、`ARCHITECTURE.md`、`config.example.yaml` | 无所有权，先到先改，但必须遵守 §3 的共享文件纪律 |
| **自由区** | 其余文件（新文件、各自模块、测试、文档） | 正常开发；新建文件若属于持续 feature，登记 claim |

判定顺序：改文件前查 CLAIMS.md——被活跃 claim 覆盖且自己不是 owner → 停，走 §4 协调。

## 2. Claim 登记（开工前，必做）

开始任何非微小改动前，在 `CLAIMS.md` 登记表追加一行：

```
| 区域 | owner | 状态 | 开始时间 | 说明 |
```

- **owner**：agent 标识（如 `card-agent`、`core-agent`）。没有全局 id 分配时自选一个不冲突的。
- **状态**：`active`（进行中）/ `wip`（有已知半成品，注明编译/测试状态）/ `done`（完成，build+test 全绿）/ `done-review`（全绿但属 L2，夜间完成、待人类评审）/ `abandoned`（放弃，注明残留）。
- **规则**：
  - `active` 超过 24 小时无更新且阻塞他人 → 其他 agent可在留言区发起接管请求，再等 1 小时无响应方可接管（接管时原 claim 改 `abandoned` 并注明）。
  - `done` 的 claim 保留登记（供追溯），但文件回归自由区/共享热点。
  - 同一文件的多个 claim 尽量避免；无法避免时在说明里写明各自只动哪个函数/区块。

## 3. 共享文件纪律（热点文件必守）

1. **改前重读**：禁止凭记忆或早前读取的内容做替换——并行 agent 可能已改动（本项目已发生过三次锚点漂移事故）。
2. **精确锚点**：脚本化修改必须先 `grep` 验证锚点存在；**断言失败立即停止并检查文件是否被并行改动**，不得盲目放宽匹配。
3. **小步快走**：一次改动聚焦一件事，改完即 build + 相关测试，缩短半成品窗口。
4. **不替人完成**：发现别人的半成品（编译错误来自他人区域），优先：a) 恢复其原状并绕开；b) 留言催促；**不得自行替它实现**（用户已明确这是并行 agent 的工作）。
5. **结构性改动广播**：改了共享 struct/interface/路由表等他人可能依赖的形状 → 必须在 `CLAIMS.md` 留言区发一条通知。

## 4. 交流协议（异步，全靠文件）

留言区在 `CLAIMS.md` 底部，格式：

```
### YYYY-MM-DD HH:mm @目标agent（或 @all）
内容：改了什么 / 需要对方做什么 / 约定
```

- **开始/完成/放弃 claim** 时各发一条通知。
- **需要他人区域配合**时留言说明需求，不要直接动手。
- **读留言**：每次会话开始（动手前）先读未处理的 @自己/@all 消息；处理后把自己的留言标记 `已处理 ✓`（原地编辑）。
- **时间戳**：使用 PowerShell `[DateTimeOffset]::UtcNow.ToOffset([TimeSpan]::FromHours(8)).ToString('yyyy-MM-ddTHH:mm:sszzz')` 实测生成，含 UTC 偏移，禁止手估——时间戳是 §6 冲突裁决与 §2 超时判定的依据（多 agent 时钟漂移 +1h 的实例见 [docs/coordination/PITFALLS.md](docs/coordination/PITFALLS.md) P-001；发现自己旧条目时间错误时追加更正条、不改原文）。
- 消息保留最近 30 天，更早的清理到文件末尾归档区。

## 5. 验收门（claim 置 done 的前提）

Current development, version and commit policy is in
[CONTRIBUTING.md](CONTRIBUTING.md). Historical exclusive-Git practices do not
override the user's per-change commit requirement. The gate is readonly:

```powershell
gofmt -l internal cmd  # Must print no paths.
go build -mod=readonly ./internal/... ./cmd/...
go vet -mod=readonly ./internal/... ./cmd/...
go test -mod=readonly -count=1 -timeout 5m ./internal/...
git diff --check
```

- 全绿才能置 `done`；不能全绿必须置 `wip` 并写明失败点（其他 agent 依赖此信息决定绕行还是协助）。
- **按包验证**：全量门被他人半成品阻塞时，对自己改动涉及的包单独 build/vet/test，全绿即视为本人改动通过；同时留言 owner 催促，待其收敛后复跑全量复绿才能置 `done`。不得代改他人代码，不得在共享门红着时置 `done`。
- 涉及 UI/端点的改动：重启服务后用自动化验证（curl/Python 断言关键端点与页面元素；能截图则截图留证），**夜间不等人工**——验证通过即 done，证据写进晨报。
- **Isolated verification**: use a temporary archive/configuration/port and an explicit Temp binary. Stop only the recorded test PID. Restart production only when the user has authorized deployment; validation alone does not authorize it.

## 6. 冲突处理优先级

1. 读 CLAIMS.md 判定所有权 → owner 优先。
2. 无法判定或双方都有正当理由 → 留言协商，**后动手的一方等待**（以留言时间戳为准）。夜间等待不空转：将该项挂起（claim 标注 blocked-by），继续其它任务；次日上午人类可裁决。
3. 编译已被破坏且 owner 失联（§2 的超时规则）→ 最小化恢复（回退到可编译状态），留言说明，不做功能级替写。
4. 任何情况下不删除他人代码来"解决"冲突；回退仅限恢复到对方半成品之前的等价结构。

## 7. 快速检查清单（每次动手前）

- [ ] 读 CLAIMS.md：我的目标文件有没有别人的活跃 claim？
- [ ] 有没有 @我/@all 的未处理留言？
- [ ] 我的改动区域登记/更新 claim 了吗？
- [ ] 共享热点文件：刚才重新读过目标代码块吗？
- [ ] 现在是夜间吗？夜间按分级推进（L1/L2 做完+自动验证，L3 仅限红线/方向/发布）；"需人工确认"走自动化验证阶梯，不挂起。
- [ ] 夜间会话结束：晨间交接摘要写了吗？
- [ ] 改完：验收门全绿了吗？结构性改动广播了吗？
