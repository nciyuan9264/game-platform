# Catan 接入 Gamebus

## 当前实现状态

已完成 3–4 人基础版、AI、独立 `roomhost-catan`、typed IDL / Go / TypeScript 协议、标准公共页面、准备房、双端对局、结算和公开物化回放。实现位于 `internal/plugins/catan` 与前端 `src/features/catan`。

- 普通阶段 120 秒，强制弃牌 60 秒；行动阶段超时结束回合，强制任务按规则自动推进。
- 玩家交易支持独立的给出 / 获得数量，报价与回应不扣资源，确认只与一人成交。
- 游戏命令携带回合与阶段版本；私有随机状态、对手资源和发展卡不进入公开视图或录像事件。
- 房间指标提供明确的 Catan typed union，并维持零进度，不从回合数推导进度条。
- 本地内存联调服务为 `cmd/catan-preview`，只绑定 `127.0.0.1`；生产入口仍使用共享 RoomHost。
- 本机跨仓库编译通过根目录 `go.work` 使用相邻 `game-platform-client`。正式发布中心服务前，需要先发布客户端协议并在后端 `go.mod` 固定其版本。

目前未部署线上，未注册或修改远端 RDS 的 Catan catalog。下面保留规则和接入设计依据。

## 已确认的范围与设计来源

新增游戏使用 `catan` 作为游戏类型和路由名，中文名为卡坦岛。用户已确认采用 3–4 人基础版，包含 AI；接入 `game-frontend`、`game-platform` 与 `pam-idl` 的现有平台链路。

原型：[Inspire Catan 画布](https://inspire.bytedance.net/prototype/canvas/6af2cd822a0cdc021b804fef)。已通过用户协助完成 SSO 登录，并取得保存版本 10、双端源码及完整设计说明。

- PC：`6af42c196ff2b702149b5245`，设计视口 1440 × 900。
- Mobile：`6af42c2b6ff2b702149b53ad`，设计视口 390 × 844。
- 设计说明：`6af42c436ff2b702149b5502`。
- 最新主题为深海、胡桃木和森林色表面；砂岩文字、陶土橙主操作、绿色交易。
- 原型具备建造选点、费用预览、报价回应、银行港口、弃牌、强盗、发展卡及地图缩放交互。
- 原型的本机 AI、演示骰子、浏览器存档、练习、示例结算属于概念原型；正式对局需要由服务端重新实现裁决与持久化。

原型与规范的取舍、实测尺寸及截图索引见前端仓库的 [UI 适配方案](../../game-frontend/docs/catan-ui-adaptation.md)。这份文件记录实现状态与接入设计；上线状态以发布记录为准。

## 复用边界

| 能力 | 现有实现 | Catan 的接入方式 |
| --- | --- | --- |
| 外框、导航、页宽 | `GameAppShell` | 配置品牌与主题，继承 PC / Mobile 几何 |
| 大厅、房间卡、排行、玩法、我的 | `GamePublicMobile` | 使用现有组件，保留 Catan 颜色、图标、配图和文案 |
| 准备房与席位 | `GameRoomMobile`、`useGameRoomPage` | 3–4 个席位、真人准备、AI 添加移除、邀请与设置 |
| 对局顶部、回放标题 | `GameMobileTopbar` | 按已有页面类型使用相应顶部栏 |
| 结算与分享 | `GameFinalResult`、`game-core/result-share` | 展示真实分项、获胜原因与现有操作 |
| 房间 API、身份、头像 | `game-core` | 新增游戏 wrapper 与领域适配 |
| WebSocket、pending、ACK、重连与接管 | `useAuthoritativeSession`、`useGameConnection` | 新增 Catan typed 消息解析与命令确认 |
| 下一局、历史、排行、回放 | `game-core`、Platform RPC | 新增游戏分支与展示模型 |
| 串行执行、日志、快照、owner fence | `internal/roomhost` | Catan 仅实现游戏接口，不复制运行时 |
| AI 身份与跨局恢复 | `internal/game/ai_identity.go` | 使用现有 AI ID、名字与恢复契约 |
| 独立镜像、A/B 发布 | `internal/roomhostapp`、`game-release` | 新增单游戏入口与发布配置 |

Acquire 是公共页面与移动端比例的基线；Splendor 参考资源与多人信息分层；Azul、For Sale 参考多人会话、合法选项、独立 RoomHost 与历史投影。Catan 的规则、交易状态机与地图拓扑独立实现。

## 后端目录与服务职责

```text
game-platform/
  cmd/roomhost-catan/main.go
  internal/plugins/catan/
    plugin.go             Definition、编解码、命令入口与阶段调度
    types.go              完整私有状态、阶段、玩家与命令领域类型
    board.go              六角拓扑、地形、数字与港口初始化
    rules.go              合法位置、建设、产出与回合推进
    trading.go            玩家报价、回应、成交与银行兑换
    development.go        发展卡、强盗与弃牌
    scoring.go            公开分、秘密分、最长道路与最大骑士团
    ai.go                 受限信息决策与合法 fallback
    view.go               玩家、公开与观战视图
    history.go            历史与回放投影
    *_test.go
    testdata/replay_frame_golden.json
```

入口调用 `roomhostapp.Run(catan.Definition())`。候选 engine version 为 `catan-v1`，replay schema 为 `1`。

浏览器 HTTP 请求仍由 PAM Gateway 转 RPC；实时命令由 Realtime Gateway 路由至独立 Catan RoomHost。中心服务只做协议适配与平台职责，不 import Catan 规则包。游戏规则不直接访问 PostgreSQL、Redis、NATS 或 RDS。

复用现有房间、对局、快照、命令日志、可靠下行、历史与录像表，不创建另一套 Catan 房间或账号存储。Catalog 必须等候选 RoomHost 就绪后注册；发布注册与本地开发分开。

## 状态机

```mermaid
stateDiagram-v2
    [*] --> match
    match --> waiting: 房主开局且全员准备
    waiting --> setup_settlement: 全员 game_ready
    setup_settlement --> setup_road: 确认起始村庄
    setup_road --> setup_settlement: 下一位起始放置者
    setup_road --> roll: 两轮蛇形放置完成
    roll --> action: 掷出非 7 并结算产出
    roll --> discard: 掷出 7 且有人需弃牌
    roll --> robber: 掷出 7 且无需弃牌
    discard --> robber: 所有应弃牌者已完成
    robber --> steal: 新地形存在可偷取对手
    robber --> resume: 无可偷取对手
    steal --> resume: 服务端随机偷取完成
    resume --> action: 骰子阶段已经完成
    resume --> roll: 掷骰前使用骑士
    roll --> free_roads: 掷骰前使用修路
    action --> free_roads: 行动时使用修路
    free_roads --> resume: 完成可用免费道路
    action --> roll: 结束回合并轮转
    action --> end: 本回合玩家达到胜利条件
    roll --> end: 本回合玩家达到胜利条件
```

`resume` 表示保存并恢复的阶段信息，不需要下发一个会停留的空过场页面。玩家交易属于 `action` 内的报价状态，不阻塞其他客户端读取公共棋盘。

完整 State 保存：房间与 roster、席位顺序、起始放置游标、当前行动者、回合编号、骰子结果、地图、建筑道路、银行库存、各玩家资源与发展卡、新购卡标记、已用卡标记、强盗位置、待弃牌玩家、待偷取对象、免费道路额度、返回阶段、当前报价及回应、成就持有者、结果与截止时间。

随机种子、随机计数器和发展卡堆顺序仅存私有状态；缺少服务端私有种子时拒绝初始化。初始化地图、洗牌、掷骰和偷牌均使用持久化随机状态；恢复时不重新生成。时间依据命令时间和持久化 deadline，规则入口不临时调用系统时钟改变结果。

初版建议普通回合 120 秒、强制弃牌 60 秒；通过现有 `TurnTimeoutSeconds` / Scheduler 接入。Catan 单独定义阶段超时，不能误用已有游戏固定 60 秒的校验。交易开关面板或提交无效命令不重置回合期限。

## 命令与权威校验

准备阶段复用 `match_ready`、`match_add_ai`、`match_remove_player`、`room_update_settings`、`match_begin`、`game_ready`。

| 命令 | 客户端提交 | 服务端裁决 |
| --- | --- | --- |
| `game_roll_dice` | 空 payload | 阶段与行动者、两颗骰子、库存产出或弃牌任务 |
| `game_build` | 类型、节点或道路 ID | 阶段、连接、间距、棋子库存、费用；原子扣费与放置 |
| `game_buy_development` | 空 payload | 库存与费用；抽卡、新卡标记、本人私有视图 |
| `game_bank_trade` | 给出和取得的资源数量 | 港口资格、最优比例、余额、银行库存 |
| `game_offer_trade` | give / want、可选对象 | 当前玩家、正整数、资源余额、禁止同资源自交换 |
| `game_respond_trade` | offer ID、接受或拒绝 | 报价有效、回应者资格与当前支付能力 |
| `game_confirm_trade` | offer ID、回应者 ID | 双方仍有资源、回应仍有效；原子成交一次并清除报价 |
| `game_cancel_trade` | offer ID | 报价发起者与当前有效报价 |
| `game_discard` | 各资源弃牌数 | 当前应弃牌者、精确数量与余额；非当前玩家也可按任务弃牌 |
| `game_move_robber` | 地形 ID | 强盗阶段、另一块地形、生成可偷取对象 |
| `game_steal` | 受害玩家 ID | 相邻建筑、有资源、服务端随机拿取；不接受资源种类 |
| `game_play_development` | 卡类型与所需选择 | 持有旧卡、本回合用卡限制、库存、阶段与效果 |
| `game_end_turn` | 空 payload | 阶段允许、无未完成强制任务、报价失效与轮转 |

每个命令均带现有 `roomID`、`matchID`、`commandID` 契约；游戏 payload 还要验证当前回合编号或任务版本，避免上一回合的延迟动作在同一玩家再次行动时生效。弃牌 / 偷牌任务使用稳定 task ID，报价使用单调递增 offer ID；普通快照更新不重新命名尚未完成的任务。开发 typed IDL 时明确各 payload，保留其他游戏的 field ID。内部超时命令携带回合 / 阶段版本和截止时间，拒绝浏览器提交、跨局和过期调度。

前端选点、候选翻页、费用预览与取消属于临时 UI 状态。服务端不接收客户端计算的骰子、资源收益、港口比例、分数、合法性或发展卡内容。命令在 cloned / staged state 上应用，成功持久化后提交状态；失败不能扣资源或改变序号。

## 规则与特殊边界

以 [官方基础版规则书](https://www.catan.com/sites/default/files/2021-06/catan_base_rules_2020_200707.pdf)、[官方规则入口](https://www.catan.com/understand-catan/game-rules) 与 [基础版 FAQ](https://www.catan.com/faq/basegame) 为准。原型对规则的摘要用于设计对照，不能代替后端测试。

- 19 地形、共享节点和边；建图结果需要验证 54 节点、72 道路边，以及邻接与港口的一致性。不要把 19 张背景图片视为规则棋盘。
- 基础版银行每种资源 19 张；发展卡 25 张，包含骑士 14、胜利点 5、修路 / 丰收 / 垄断各 2。每位玩家最多 15 条道路、5 座村庄、4 座城市。完整私有状态与测试需要检查这些总量。
- `InitRoom` 验证人数容量为 3 或 4，`match_begin` 验证实际入席人数至少 3；房间创建与前端选项采用同一限制。
- 开局使用两轮蛇形放置；每个起始村庄立即配一条相连道路；只有第二座起始村庄领取资源。
- 村庄间距、正常村庄与自己的道路连接、对手建筑截断、城市升级与棋子回收、道路 / 村庄 / 城市棋子上限分别验证。
- 建造费用由服务端表定义；城市升级净增 1 分，不能按新建城市再加 2 分。
- 产出按地形、数字、强盗和建筑等级计算；银行不足时按该种资源的受益玩家集合处理，不能按玩家遍历顺序先到先得。
- 玩家交易必须涉及当前回合玩家。报价和接受不扣资源，发起者选择一人确认才成交；余额变化后再次校验。结束回合或修改报价使旧报价失效。
- 普通 4:1、通用港口 3:1、专用港口 2:1。港口资格来自对应节点上的本人建筑，道路经过不算。
- 掷出 7 时资源手牌超过 7 的所有玩家弃一半，向下取整；发展卡不计入。全部完成后才能移动强盗，不能先交易规避。
- 骑士直接移动强盗并偷取，不触发弃牌；掷骰前使用后返回 `roll`，行动时使用后返回 `action`。
- 新购非胜利点发展卡本回合不可使用，每回合最多使用一张非胜利点卡；胜利点卡不受该用卡限制。
- 修路可完成最多两条合法免费道路；不足两枚或第二条无合法位置时按规则完成，不能卡死阶段。
- 丰收可选择同种资源两张，检查银行库存；垄断只选择一种资源并收取全部对手的该种资源。
- 最长道路计算无重复边的连续路径，处理分叉、闭环、对手建筑截断和原持有者平手保留；不能直接统计道路总数。
- 最大骑士团依据已使用骑士，处理门槛、超越与平手。
- 本人在自己的回合达到至少 10 分获胜，包含秘密胜利点；对手在别人的回合达到 10 分不提前终局。开始回合和增加分数后都检查，不能仅在结束回合检查。
- 终局以实际获胜者为 rank 1；其他名次和同分展示使用明确的后台排序契约，不能因为对手秘密分更高而覆盖真实胜利者。

## AI、隐私、回放

AI 使用单独构造的决策视图，只读自己的资源与卡、公开地图、玩家公开总数、银行和当前报价。它不能读取对手手牌种类、秘密胜利点、发展卡堆顺序、随机种子或下一次骰子。

初版采用稳定的合法动作评分：起始产出概率和资源组合、建设可达性、城市与分数收益、港口价值、手牌超限风险、公开的道路 / 骑士竞争、交易对自身计划的收益。相同评分稳定排序。输出普通游戏命令，并再次经过引擎校验；fallback 与自动超时操作也走同一入口。

| 下发对象 | 可见内容 |
| --- | --- |
| 本人 | 本人资源明细、旧卡 / 新卡、秘密分、合法选项与当前任务 |
| 其他玩家 | 公开分、资源总数、发展卡数量、已打出骑士、道路与建筑 |
| 延迟观战 | 公开视图，不包含任何玩家私有资源或卡面 |
| 公开录像 | 公开棋盘、事件与最终分项；不通过 raw payload 暴露弃牌或抽卡内容 |
| 私有恢复状态 | 完整 State，仅供 RoomHost 恢复与审计 |

特别检查 `currentEvent.payloadJSON`、语义日志、错误、命令回执和广播效果，不能因视图做了过滤而从另一条通道泄露手牌。购买发展卡只公开“购买一张”，偷牌的资源种类仅相关玩家可见；公开动作日志不直接复用完整命令 payload。

历史复用 `HistoryProvider`，写入 FinalScore、FinalRank、IsWinner 与结果分项。回放保存 `roomData`、`playersData`、`result` 物化帧；在线 RPC 读取帧，不加载当前 Catan 引擎重算旧局。保留 engine version 与 replay schema version 的兼容契约。

排行先复用多人游戏平均名次及完成场次，个人页展示真实场次、胜场、胜率和分数。大厅没有固定总回合，不从 turn counter 推导进度条。

## 协议与发布接入清单

1. 新增 `pam-idl/idl/game_platform/v1/catan.thrift`，定义地图、建筑道路、公开玩家、本人的私有状态、合法选项、任务、报价、结果与录像。
2. 在 `realtime.thrift` 追加 ClientCommandPayload / RoomView 分支，在 `history.thrift` 追加 ReplaySnapshot 分支；保留已有 field ID。
3. 运行 `game-platform-client/scripts/generate.sh` 与前端 `pnpm generate:api`；不手改 `kitex_gen` 或 `src/api/generated`。后端 `generate-rpc.sh` 生成 Auth / Admin / Control，不能代替 Game Platform 客户端生成。
4. 增加 contracts 游戏常量、离线 plugins registry、Gateway union 解包、RPC 录像适配和必要的房间超时校验；中心服务不加载规则。
5. 为独立入口增加单游戏 self-test、Compose A/B slot、镜像和 artifact 变量、CI 构建矩阵、发布游戏选项。
6. 更新 changed-release-components、engine-version-bump、validate-prod-config、deploy-game-slot 与 regression 的游戏清单和测试。
7. Catalog 注册依据候选引擎版本与 ready heartbeat；RDS schema 沿用现有 migration 流程，不在引擎内执行 SQL。

## 实施顺序与验收

1. **设计适配**：完成原型、Acquire 与治理规范对照，记录素材来源、几何和页面映射。
2. **规则内核**：地图与起始放置、产出与建设、交易、强盗与发展卡、计分；完成纯规则测试。
3. **运行时与协议**：独立 RoomHost、AI、超时、私有视图、历史 / 回放、typed codegen 与平台分支。
4. **前端**：共享公共页、准备房、真实会话；对局按 PC / Mobile 展示拆分，接入原型视觉和上下文交互。
5. **全局接入**：首页、排行、战绩分享、开发预览、回归与独立发布配置。
6. **联调**：多客户端真人 / AI 对局、刷新恢复、多端接管、下一局、终局与回放，再准备开发服务器可部署产物。

规则测试覆盖资源 / 卡牌 / 棋子守恒、地图拓扑、初始两轮、合法连接与间距、银行极端库存、并发报价和过期回应、全部强盗阶段、五类发展卡、道路图形与成就转移、秘密分与回合终局。

运行时测试覆盖非法命令不改状态、确定性恢复、AI 信息边界与合法 fallback、阶段定时器过期拒绝、跨局命令、重复成交、回放脱敏、golden fixture 和入口只有 Catan。

前端至少在 1440×900、1024×768、2560×1440、390×844、360×800、320×568 验收大厅、准备房、两轮放置、对局、交易、弃牌、发展卡、结算和回放。实际对比 Acquire 的 header、hero、卡片、字体、触控与滚动，不只检查是否出现横向溢出。

最终门禁为 IDL validator / codegen 一致性、后端 gofmt / vet / tests 与发布脚本检查、前端 lint / tests / build 和浏览器回归。规则与布局通过后才进行开发环境联调。
