# Carcassonne 接入 Gamebus

首版为经典基础版：2–5 人、72 块地块（包括起始地块）、每人 7 枚可用随从，包含农夫，不启用河流与修道院长扩展。游戏从起始地块和 0 分开始。原型的预设中盘与循环示例牌组只用于设计审阅。

原型来源：[用户画布](https://inspire.bytedance.net/prototype/canvas/6af2cca4046d110256e7ce22)。审阅使用已保存版本 1；PC 和 Mobile 提供同一份响应式预览 bundle。设计说明、两份源码、插画来源与原型/平台截图归档在 `../.artifacts/carcassonne/`。

## 平台职责

```mermaid
flowchart LR
  Web[React 游戏页面] --> HTTP[PAM Gateway / Platform RPC]
  Web --> WS[Realtime Gateway]
  HTTP --> Control[Control Plane]
  Control --> Host[Carcassonne RoomHost]
  WS --> Host
  Host --> Engine[规则 / 地图拓扑 / AI / 计分]
  Host --> Shared[共享快照、命令日志、可靠下行、历史]
```

`cmd/roomhost-carcassonne` 调用现有 `roomhostapp.Run`，进程只承载 Carcassonne。账号、房间生命周期、会话接管、下一局、日志持久化与延迟观战使用平台既有机制。规则包不访问 RDS、Redis 或 NATS；中心服务只处理协议和物化回放。

复用现有房间、对局、操作日志、快照、历史和 game_catalog 表。无需新增游戏专属 SQL 表或修改线上数据。实际启用新房间必须由既有发布命令在候选 RoomHost ready 后注册 catalog。

## 状态和命令

状态机：`match → waiting → place_tile → place_meeple → turn_result → place_tile`，牌堆耗尽后进入 `end`。计分发生在随从步骤之后，因此可以派出随从到本手刚完成的空区域并立即得分。完成区域中所有随从收回；农夫留到终局。

准备阶段复用 `match_ready`、`match_add_ai`、`match_remove_player`、`room_update_settings`、`match_begin`、`game_ready`。

| 新命令 | 参数 | 权威校验 |
| --- | --- | --- |
| `game_place_tile` | x、y、rot、turnNumber | 当前玩家与阶段、回合版本、至少一条共享边、全部相邻地形一致 |
| `game_place_meeple` | feature、turnNumber | 新地块内的区域、连通区域无人占领、随从库存；空 feature 表示跳过 |
| `game_next_turn` | turnNumber | 当前玩家、计分阶段和回合版本 |

ClientCommand 使用生成的 `carcassonne.placeTile/placeMeeple/nextTurn` union。跨局由 RoomHost 的 matchID 契约拒绝；旧回合由 turnNumber 拒绝。所有命令在 cloned state 上执行，校验完成后提交，无效命令不会扣随从或改动地图。

地图使用城市/道路边端口和农田半边端口。相邻农田半边在接缝处反向对应，处理直路两侧、岔路、不同城市段、贯通城市及修道院周边田地。区域分数按不同地块去重；同一地块内的两个城市段可以连入同一城市，而地块只计一次、对应纹章按城市段计入。

农田通过相邻城市段找到已完成城市，并用整个城市连通分量的稳定键去重，不能按邻接次数加分。多数随从得全额，并列各得全额。道路、城市、修道院和农田的累计分项与总分保持一致。

## 随机、AI 与恢复

经典 A–X 24 类地块频数存于 `tiles.go`。服务端从 72 块中移除固定 D 起始地块，洗牌其余 71 块。随机种子、随机计数器、牌堆顺序和抽牌位置只存在私有状态；断线恢复使用保存状态，不重洗牌。公开快照只给当前地块、余量、地图、驻守、分项、合法位置和本手区域反馈。

AI 只分析当前地块、公开地图、驻守与随从库存。启发式考虑完成己方区域、对手收益、可驻守区域和随从成本；农夫优先考虑已完成城市与剩余牌数。AI 输出与真人相同的命令，重新经过规则校验；没有读取未来牌堆的能力。

真人拼地块和随从阶段共用 60 秒期限，确认地块不会额外增加时间。超时自动完成合法放置及随从选择；计分展示最多 6 秒，可由当前玩家提前进入下一手。过期 timer 携带回合版本并检查 deadline，浏览器不能提交内部 timer 命令。

`HistoryProvider` 保存物化 `roomData/playersData/result` 帧、FinalScore、FinalRank 与 IsWinner。线上 RPC 读取历史帧，不依赖当前引擎重新模拟旧局。多人同分共享胜利，排行使用现有平均名次与完成场次。

## 前端

`src/features/carcassonne` 使用 `api/model/hooks/components/pages/styles/assets` 结构。大厅、排行、指南、个人页、准备房、确认弹窗、头像、最终结果和分享动作复用 GameUI / game-core；新增展示主要为地图、旋转预览、随从选项和区域反馈。局部选择在 match、turn 或 phase 变化后失效，不把预览写入权威状态。

双端几何、滚动、圆形标记与原型适配记录见 [UI 适配](../../game-frontend/docs/carcassonne-ui-adaptation.md)。

## 验证和本机预览

```sh
# 在 game-platform 目录
GOROOT=/usr/local/go GOCACHE=/tmp/gamebus-catan-go-cache go test ./...
GOROOT=/usr/local/go GOCACHE=/tmp/gamebus-catan-go-cache go vet ./...
GOROOT=/usr/local/go GOCACHE=/tmp/gamebus-catan-go-cache go run ./cmd/roomhost-carcassonne self-test
GOROOT=/usr/local/go GOCACHE=/tmp/gamebus-catan-go-cache go run ./cmd/carcassonne-preview
```

本机联调服务仅允许绑定 127.0.0.1，默认 WebSocket `ws://127.0.0.1:18193/ws`。它使用真实引擎与 AI，但不连接真实账号或数据库，不作为生产服务部署。开发页面查询参数 `engine` 可接入它；浏览器回归 `CARCASSONNE_PREVIEW_WS` 指向该地址。

纯规则测试覆盖 2–5 人/多个种子的完整对局、守恒、每次状态序列化恢复、非法命令原子性、端口覆盖、完整/未完整计分、道路闭环、农田分隔和相邻城市去重、多数/并列、占领限制、过期 timer 和 AI 信息边界。RPC 测试覆盖真实 Thrift metrics 编解码；Gateway 测试覆盖新 union 解包。

发布增加独立镜像、A/B Compose slot、CI 构建、发布游戏选项、组件变更检测、引擎版本门禁、回归操作与环境变量。上线顺序遵守现有 runbook：IDL / client 版本固定 → 中心服务兼容协议 → 新 RoomHost ready → catalog 注册 → 前端启用。当前开发 checkout 使用相邻 client，正式发布前需固定包含新增类型的 client 版本。

规则依据：[官方基础规则](https://www.hans-im-glueck.de/wp-content/uploads/2024/11/Carcassonne-v3_Rulesheet_EN_web.pdf)、[官方农夫补充规则](https://cdn.svc.asmodee.net/production-zman/uploads/2024/09/carcassonne_v3_supplement_en.pdf)、[基础地块参考](https://wikicarpedia.com/car/Base_game/en)。官方新版本盒内 84 张包含 12 张河流；首版采用排除河流的经典 72 张。
