# 胡闹运动会 · Gamebus 接入记录

## 已实现范围

游戏标识 `hunao`，引擎版本 `hunao-v1`。首版支持 3–6 名玩家、真人与 AI 混合、完整 36 名基础选手和四场比赛；房主可选择两轮蛇形招募或随机组队，以及温和/狂野交替或全程温和赛道。两人、双选手变体和原型自定义训练队伍未纳入首版。

使用用户确认的 [胡闹运动会画布](https://inspire.bytedance.net/prototype/canvas/6b34f71a4b15cf0213abc422?from_source=copy-canvas-link)，读取保存版本 19：PC v2.0 `6b35dc62081b630214c70906`、Mobile v2.0 `6b35dc70081b630214c7096b`、设计说明 `6b35dc87081b630214c709f7`。排除链接显示地址中的 Carcassonne/Yahtzee 画布 `6af2ccba…`。

36 名能力以新版原型及资料包的 32 页英文修订规则书为依据，转为 Go 权威裁判。狂野格核对英文印刷棋盘：1、13 星格；5、18、26 绊倒；7 +3、11 +1、16 −3、23 +2、24 −3。移动端折返不改变格号及规则位置，飞艇的第二拐角仍为逻辑 15 格。

用户授权由实现者确定两项原型约定：第四场金杯/银章为 6/4 分；模仿猫独自领先时保留最近复制的能力。两项已在玩法页明确标为平台约定。

## 复用与职责

复用现有 Platform RPC、Gateway、RoomHost、账号/房间/AI 身份、串行命令、快照持久化、调度、下一局、战绩排行和物化回放。参考 Yahtzee 的骰子权威与调度、Catan/Carcassonne 的阶段及回放、六牛的同时提交投影，不创建第二套账号或传输服务。

```text
internal/plugins/hunao/
  types.go         私有状态、序列化任务、选手及决策
  catalog.go       36 名稳定角色 ID 与赛道常量
  random.go        可恢复随机游标、洗牌与首位判定
  recruiting.go    两轮蛇形招募、随机组队
  tournament.go    秘密选人、比赛切换、积分及终局
  referee.go       任务派发、主回合、最终骰子与修正
  abilities.go     赛前、回合外、复制等角色能力
  movement.go      路径、传送、同时到达、停格与冲线
  plugin.go        生命周期、严格解码、原子执行及调度
  ai.go            隐私受限的合法策略
  view.go          玩家/观战投影及下一局设置
  history.go       战绩、公开帧与旧回放适配
  rules_test.go    规则、恢复、隐私和完整赛程
cmd/roomhost-hunao/main.go  生产单游戏进程
cmd/hunao-preview/main.go  本机真实引擎体验
```

实现 `Engine / AIPlanner / Scheduler / HistoryProvider / LegacyReplay`，接入插件注册、Gateway、RPC 人数/超时/metrics/回放映射；超时固定 120 秒。发布侧接入 CI 构建、变更组件识别、可选 Compose A/B 槽位、版本校验和回归入口。

## 状态与命令

准备房 → 招募 → 秘密选人 → 赛前能力/比赛 → 单场结果 → 下一场秘密选人；第四场后最终结算。平台生命周期仍使用 `match / waiting / play / end`。

领域命令为 `game_configure`、`game_draft_athlete`、`game_lock_athlete`、`game_race_action`、`game_next_race`。玩家提交意图，服务器产生骰子、位置、能力结果和积分。行动携带 `turnNumber / phaseVersion`，能力选择还携带 `decisionKey`；过期、非法、越权操作原子拒绝，保留原状态和随机游标。

秘密选人只向本人发送自己的队伍及选择，其他人仅收到锁定数量；全部锁定后一次揭晓。单人锁定不推进共用阶段版本，支持并发提交。未公开牌库、未来随机数及其他人的私有选择不进入玩家或 AI 投影。公开回放使用当时公开帧，命令 payload 清为 `{}`。

随机数采用私有 SplitMix64 和拒绝抽样，种子及游标随快照保存。能力暂停点与队列为可序列化任务，恢复不重新投骰。下一局保留组队方式与赛道配置，清空赛事数据。

## 裁决语义

- 主移动、独立移动、传送分别处理；传送不触发越过，零移动不触发移动能力。
- 同时到达具有批次语义，不触发共同停格能力；吸盘鱼保留被跟随者先结算的顺序。
- 只有最终骰子触发点数响应；绊倒下一次跳过主移动且不投骰。
- “可以”的能力才可放弃；赛前及回合外决策由对应玩家操作，超时走同一合法入口。
- 第二个名次产生立即结束；策划大师可同时取得金杯和银章。仅剩一名存活选手时分配剩余名次，完赛/淘汰后停用能力。
- 蛋、双胞胎及模仿猫保留角色与能力来源；模仿猫一个动作内锁定目标，动作结束后才处理新的并列选择。
- 西西弗斯可扣除累计分，总分最低为零。每名选手整局使用一次，同分共享胜利。
- 用因果状态及队列签名识别循环，不沿用原型的 70 次动画截断；异常超过 20,000 个任务返回错误并回滚。

## 协议与验证

源协议 [hunao.thrift](../../pam-idl/idl/game_platform/v1/hunao.thrift) 在房间 metrics、实时 command/view、历史 replay unions 使用字段号 33，MatchSetupView 使用字段号 3。通过现有生成流程更新 Go client 和前端类型，保留其他游戏的未提交协议。

已通过：36 名选手各三次单场并逐步恢复快照；24 个不同种子的 3–6 人完整四场赛事；同时停格/传送/重掷/绊倒/双奖/长链/占格/复制专项；玩家、观战、AI、公开回放隐私；过期命令原子性和下一局设置。插件注册、Gateway、RPC、两个进程入口、发布组件/槽位脚本和 regression 检查通过。

前端真实引擎浏览器旅程、Acquire 对照、短屏、回放及生产包验证见[UI 验收](../../game-frontend/docs/hunao-ui-preparation.md)。

本机真实 WebSocket 还通过 390×844 的完整前端赛事旅程：一名真人加三名 AI，92 次前端操作后完成四场并进入最终排名，无页面错误。

本机体验是一名真人加三名 AI，每个连接独立开局，重连会新开赛事。生产使用共享 RoomHost 持久化及恢复流程。2026-12-31 已部署腾讯云生产环境并通过真实账号、断线恢复和 RDS 结算/历史/回放验收；正式入口为 [胡闹运动会](https://board.gamebus.online/game/hunao)。素材来源和授权边界见[素材记录](../../game-frontend/src/features/hunao/assets/README.md)。

## 正式上线记录

运行源码 `a05542f05c981531003e7ae305cd3c0ce3ddfbf6`，引擎 `hunao-v1`、回放 schema 1；IDL PR #12、生成客户端 PR #11、后端 PR #21 已合并。后续 CI 修正使用完整 IDL SHA，未修改运行逻辑。

Hunao A 节点 ready，catalog revision 1 开启新房间。仅更新 platform-rpc、gateway，并新增 roomhost-hunao-a；41 个其他运行容器保留原版本。PAM 的 GamePlatformService 已晋级至新协议，单帧与分页回放均可读取 Hunao 数据。

真实线上赛事 `hunao_694bymrwrcg7-r1` 完成四场及 84 次操作，包含三名 AI；过期命令拒绝、网关断线重连通过。RDS 历史 `2264`、四人结算卡、361 个公开回放快照、统计和平均名次排行通过。测试房间已关闭，临时认证已撤销。

前端已通过完整发布门禁并由 main Actions 发布；当前双端几何、主题和实站记录见前端 UI 验收文档。原有本机验证数据保留为开发阶段证据。
