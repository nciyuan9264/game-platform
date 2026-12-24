# Ticket to Ride 接入 Gamebus

采用经典美国版 `tickettoride`，2–5 人，36 城市 / 100 铁路 / 30 目的地票，包含 AI。规则依据 [官方 2024 基础规则](https://cdn.svc.asmodee.net/staging-daysofwonder/uploads/2024/07/7201-T2R-Rules-EN-20240423_LOWRES.pdf)，不混用欧洲版和 USA 1910 扩展。

## 实现与复用

`internal/plugins/tickettoride` 提供 `game.Definition`，engine version 为 `tickettoride-v1`，replay schema 为 1。`cmd/roomhost-tickettoride` 仅加载该游戏；生产房间执行、身份、可靠下行、命令去重、断线接管、快照、日志和下一局继续复用 `roomhost` / `roomhostapp`。中心服务只有协议及历史投影适配，不加载铁路规则。

- `catalog.json` / `catalog.go`：经典地图与票池；前端 catalog 同源提取自原型，只用于绘图和本地规划。
- `types.go`：完整私有状态、玩家、命令、公开事件及分项计分。
- `rules.go`：抽牌、补市场与重洗、同色支付、双线路、选票、回合推进、连通与最长不重复边路径、终局排序。
- `plugin.go`：房间生命周期、串行命令入口、clone 后校验提交、定时器和 AI 调度。
- `ai.go`：独立脱敏决策状态，只用本人手牌 / 车票与公共市场、铁路归属；按目的地剩余路径和线路收益规划，不读取对手牌面或随机状态。
- `view.go`：本人 / 对手 / 观战视图。
- `history.go`：物化公开回放与最终名次。旧局读取物化帧，不用当前引擎重算。
- `plugin_test.go` / `testdata`：规则、守恒、私密视图、48 组完整 AI 对局、每步恢复一致性与 replay golden。

复用既有账号、房间、对局、事件、快照、战绩和排行榜表；没有新建另一套游戏存储。

## 状态机与权威命令

`match → waiting → initial_tickets → turn → draw/tickets → turn → end`。

准备房使用共同命令。所有游戏命令带 `turnNumber` / `phaseVersion`；明牌抽取另带预期 `color`，避免市场变化后点到另一张牌。非法支付、过期命令和错误票 ID 在 cloned state 上失败，不改变牌、车厢、随机计数或期限。

| 命令 | 权威校验 |
| --- | --- |
| `game_draw_train` | 本人回合、turn/draw 阶段、市场索引与预期颜色；第二张禁止明牌机车，暗抽机车仍计一次 |
| `game_claim_route` | 未占领、双线路规则、足够车厢、匹配牌色、合法机车数量、一次支付完整长度 |
| `game_draw_tickets` | turn 阶段及票堆非空，揭示后锁定行动 |
| `game_keep_tickets` | 本次票 ID 无重复、初始至少 2 / 后续至少 1；未选票入堆底 |
| `game_pass` | 仅当确实没有任何合法抽牌、修路或取票行动；全员无行动时结束堵塞局 |

开局先为所有玩家发 4 张牌和 3 张票，避免先决策者退回的票影响其余玩家初始发票。房主为首位，按座位顺序轮转。正常每手 120 秒，等待入场 30 秒；无效命令不刷新期限。随机 seed / counter、牌堆和票堆持久化；恢复不重洗。

玩家行动后剩 0–2 节车厢触发最后一轮，所有玩家（含触发者）各再行动一次。最长铁路允许重复城市、禁止重复铁路，不把分叉总数直接相加。并列最长各 +10；总分平手比较完成票数、最长奖励，仍平手共同获胜。

牌和票库存有完整守恒校验；市场无法凑出少于三张机车的合法五张组合时保留可操作市场，避免无限补牌循环。该极端耗尽处理与严格无动作 pass 在规则代码中明确独立。

## 信息边界与协议

本人收到九种牌的数量、保留票、当前待选票和合法线路。对手只收到线路分、车厢、手牌和车票数量。公开语义日志不写暗抽结果或目的地票 ID；观战和回放不带 `self`。终局才公开各人的车票与完整分项。

`pam-idl/idl/game_platform/v1/tickettoride.thrift` 定义 typed action / view / replay；在实时、历史和 metrics union 追加分支，保留旧 field ID。客户端 Go 和前端 TypeScript 由既有 codegen 生成。Gateway 解包，Platform RPC 处理 metrics 和物化回放；票和手牌不从事件 payload 泄露。

没有固定总回合，大厅 metrics 为 0 / 0，不从回合数造进度条。排行沿用平均名次及完成场次，最终分数和名次进入标准历史与分享卡。

## 验证与发布

本地真实引擎联调入口 `cmd/tickettoride-preview` 仅监听 127.0.0.1。这是每个连接独立的开发牌局，不替代生产 RoomHost 的多客户端和持久化运行时；刷新该开发入口会创建新局。

已增加独立镜像构建、A/B Compose、CI/deploy 游戏选项、变更组件识别、版本检查、部署脚本及回归场景。Catalog 注册要在目标 RoomHost ready 后执行；本次没有注册或修改 RDS，也没有部署开发或生产服务器。

验证命令：

```bash
env -u GOROOT GOCACHE=/tmp/gamebus-catan-go-cache go test ./internal/plugins/tickettoride ./internal/rpc ./internal/gateway ./cmd/regression ./internal/roomhostapp
env -u GOROOT GOCACHE=/tmp/gamebus-catan-go-cache go vet ./internal/plugins/tickettoride ./cmd/roomhost-tickettoride ./cmd/tickettoride-preview
env -u GOROOT GOCACHE=/tmp/gamebus-catan-go-cache go run ./cmd/roomhost-tickettoride self-test
bash scripts/changed-release-components-test.sh
bash scripts/deploy-game-slot-test.sh
```

前端设计与实测见 [UI 适配记录](../../game-frontend/docs/tickettoride-ui-adaptation.md)。正式上线还需发布客户端协议版本、构建候选镜像、注册 catalog 并做目标环境多客户端回归，按平台现有发布流程推进。
