# Yahtzee 接入 Gamebus

首版使用 `yahtzee` 游戏类型、`yahtzee-v1` 引擎和回放 schema 1。支持经典 1–4 人、单人挑战、真人 / AI 混合席位、完整十三项计分、上区奖励、重复五同奖励和 Joker 强制填写顺序。同分并列。

原型来自用户的 [Inspire Yahtzee 画布](https://inspire.bytedance.net/prototype/canvas/6af2ccba137b9d02512fdf1f)，已读取当前快照和 v1.1 artifact `6af423fc2da1cc021331c3c6` 的源码与设计说明。经典规则依据 [Hasbro 说明书](https://www.hasbro.com/common/instruct/yahtzee.pdf)。原型的本地对局、浏览器存档和示例成绩不作为正式平台数据来源。

## 复用与职责

| 能力 | 实现 |
| --- | --- |
| 页面框架、宽度、顶部 / 底栏 | GameAppShell；Acquire 是公共页面几何基线 |
| 大厅、房间卡、排行、指南、我的 | GamePublicMobile 与平台业务 hooks |
| 准备房、席位、邀请与设置 | StandardGameMobileRoom、useGameRoomPage |
| WebSocket、ACK、pending、重连、接管 | useAuthoritativeSession、useGameConnection、共享 Gateway |
| 结算与分享 | GameFinalResult、GameFinalResultActions、result-share 主题 |
| 下一局、历史、排行、回放 | Platform RPC 与 game-core |
| 串行执行、快照、日志、调度、owner fence | 共享 RoomHost；插件只实现游戏规则与投影 |
| AI 身份、跨局恢复 | game.ResolveAIIdentity 与现有 roster / next-match 契约 |
| 独立镜像及 A/B 晋级 | roomhostapp、既有发布脚本和 Compose |

Can't Stop 提供骰子、多人回合与调度参考；Catan / Carcassonne 提供当前公共页面和 typed 协议接入参考。Yahtzee 的规则、骰子状态和计分卡独立实现。

## 后端结构

```text
cmd/roomhost-yahtzee/main.go
internal/plugins/yahtzee/
  types.go      私有状态、公开计分领域对象与版本
  rules.go      经典计分、合法类别、随机骰子与回合推进
  plugin.go     房间生命周期、原子命令、校验、调度与 AI 请求
  ai.go         公开信息下的留骰 / 重掷 / 计分策略
  view.go       真人、观战与公开计分卡
  history.go    真实战绩和物化回放
  *_test.go
  testdata/replay_frame_golden.json
```

客户端只提交留骰索引或类别，不提交骰子点数、得分或奖励。三个游戏命令携带 `turnNumber` 和 `phaseVersion`。阶段过期、非当前玩家、第四掷、已填类别及非法 Joker 选择都会被拒绝，原状态保持不变。

骰子由服务端私有种子和 counter 产生，通过拒绝采样避免取模偏差；两者写入私有快照，恢复后继续相同随机序列。真人视图、AI 请求与公开回放不包含未来随机状态。AI 的命令和真人通过同一规则入口裁决。

每手 120 秒，初始同步等待 30 秒。留骰与重掷不会延长整手时限；超时仅接受无客户端连接身份的内部调度命令，完成当前合法手牌。无人房间继续复用三次检查关闭机制。

进度为所有已填写类别总数 / `13 × 已开局玩家数`；准备房总数为 0。胜者、名次与总分来自完整计分卡；分项包括上区、上区奖励、下区和额外五同奖励。

## 协议与发布

`pam-idl/idl/game_platform/v1/yahtzee.thrift` 定义 room view、命令、回放与计分对象。Yahtzee 在共享 unions 使用独立的字段号 30，保留工作区其他新游戏的已有字段号。Go / TypeScript 文件通过既有脚本生成。

已接入房间 metrics、typed 命令解包、物化回放、平台入口、回归首动作、独立 A/B slots、CI 和变更组件识别。首次上线仍需通过 `game-release register` 注册 catalog，再发布共享协议、中心服务、Yahtzee RoomHost 与前端。本次没有修改远端 RDS 或部署线上。

本机使用根目录 `go.work` 的相邻客户端协议；正式发布前需将生成的客户端发布为版本并在后端依赖中固定。

## 本地联调

```bash
cd game-platform
env -u GOROOT GOCACHE=/tmp/gamebus-yahtzee-go-cache go run ./cmd/yahtzee-preview
```

只监听 `127.0.0.1:18194`，每个连接创建独立测试牌局；生产入口为共享 RoomHost。浏览器 E2E 使用临时二进制及随机端口，结束后关闭。

```text
/game/yahtzee/match?__preview=1&game=yahtzee&scene=play&controls=0&roomID=PREVIEW-YAHTZEE&engine=ws%3A%2F%2F127.0.0.1%3A18194%2Fws
```

开发 fixture 使用真实规则与公开 view builder 生成，提供 `play`、`roll`、`result`；fixture 是只读布局场景，不代替真实联调。该 bootstrap 不进入生产包。
