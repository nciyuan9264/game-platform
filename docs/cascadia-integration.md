# Cascadia · 卡塞卡地亚之旅接入

## 本次范围与当前状态

用户已确认经典基础版，支持好友和 AI 对局。平台标识使用 `cascadia`；协议、房间、账号、历史和回放接入 Gamebus，不使用兴趣卡运行时。

原型入口为 [Inspire 画布](https://inspire.bytedance.net/prototype/canvas/6b34fbf093130c020cf65033?from_source=copy-canvas-link)。已在用户完成 SSO 后审阅 v1.3 深林主题（artifact `6b35e200cd812f023da86959`）及完整源码。主题、动物图标、原创风景与粒子反馈沿用原型；固定画布、系统栏、贴边圆形文字和选择后收缩市场没有导入 Gamebus。源码与素材来源保存在工作区 `research/cascadia/prototype-v1.3` 和前端 assets/provenance.json。

规则依据为 [发行商基础版说明书](https://www.alderac.com/wp-content/uploads/2021/08/Cascadia-Rules.pdf)。基础版包含 85 块栖息地（25 块关键地块）、100 枚动物（五种各 20）、5 块三连起始地和 20 张 A–D 动物计分卡。每位玩家 20 手；计分包括动物、各地形最大连通区、人数相关的地形多数奖励、剩余自然标记。平分先比较自然标记，再并列胜利。

## 后端边界

沿用 `internal/game.Definition` / `internal/roomhostapp.Run` 和统一 Gateway → RoomHost → command log → snapshot 流程。`internal/plugins/cascadia` 拥有规则，不引入独立 HTTP 服务或第二套玩家身份。

| 文件/能力 | 职责 |
| --- | --- |
| `types.go` / `catalog.json` | 六角坐标、经典地块/起始地、公开盘面、私有随机状态 |
| `geometry.go` | 邻接、旋转后六条边的地形、连通区、合法候选 |
| `rules.go` | 四组市场、过度繁衍、自然标记、放地块/动物、补充与 20 手终局 |
| `scoring.go` | A–D 动物规则、地形最大连通区与多数奖励、平分处理 |
| `plugin.go` | 房间准备、命令校验、原子应用、断线、超时与引擎版本 |
| `view.go` | 真实公开状态、合法行动、权威分项；不暴露牌堆顺序或随机种子 |
| `ai.go` | 仅从市场、公开盘面与当前目标规划；按同样合法行动落子 |
| `history.go` | 统一历史投影、命令回放、结果与分项 |

公共准备命令继续使用 `match_ready / match_add_ai / match_remove_player / match_begin / game_ready / room_update_settings`。AI 身份、请求与调度复用 `game.ResolveAIIdentity`、`game.AIRequest`、`game.ScheduledCommand`。恢复和回放保留随机种子与计数器，使同一命令序列可重现。

领域命令携带 `turnNumber`，由权威会话的 matchID/commandID/seq 与插件一起拒绝旧轮次、重复确认和非当前行动者写操作。放置地块与动物可以先后完成，动物可退回袋中；确认整手后才补市场与轮换玩家。保留可取消的本地预览，服务端不接受前端分数或随机结果。

自然标记有两种用途：跨组选择任意地块与动物，或重抽任意动物。四枚同类自动重抽；三枚同类每手可免费重抽一次。替换时暂时移出旧动物，完成过度繁衍处理后再归袋，不能让被替换的动物参与同批重抽。

## 协议与平台接入

在 `pam-idl/idl/game_platform/v1/cascadia.thrift` 定义领域数据和命令，追加 realtime RoomView/ClientCommandPayload、history ReplaySnapshot、room RoomMetrics 的独立字段，不改已有字段号。生成 `game-platform-client` 和前端 typed API，再接 Gateway 命令映射、RPC 视图/回放和有界进度 `已完成手数 / 玩家数 × 20`。

前端使用 `features/cascadia/{api,model,hooks,components,pages,styles,assets}`。房间、会话、历史、排行、统计、下一局与退出复用 game-core；只保留领域 parser、选择状态与棋盘。公共页和对局几何详见相邻前端 [适配文档](../../game-frontend/docs/cascadia-ui-adaptation.md)。

## 验收要求

规则验证须覆盖计分卡、六角旋转/连通、市场耗尽、自然标记消耗与获取、同类动物重抽、动物弃置、地形奖励平分、AI 完整对局、状态恢复与命令回放。浏览器使用真实本机引擎完成创建/准备/AI/落子/结算/下一局/回放，并测量同页选点、取消、旋转、阶段、pending 和当前玩家变化。

## 实现与验证记录

后端已注册 `cascadia-v1`，RoomHost 使用 `cmd/roomhost-cascadia`；规则和协议实现完成，未发布线上。领域命令为：

- `game_commit_turn`：`turnNumber/tileIndex/animalIndex/q/r/rotation` 必填，另带动物坐标或放归、是否使用自然标记；原子确认整手。
- `game_refresh_wildlife`：`turnNumber/indices/useNature`；三只同类每手一次免费重抽，付费重抽消耗一枚。
- `game_configure`：准备房由房主提交五种动物的 A–D 卡。

协议字段追加为 realtime payload/view 34、setup 4、metrics 34、history snapshot 34，Go 客户端与前端 API 已生成。Gateway 限制 Cascadia 命令只能携带一个领域分支。

Go 专项覆盖 A–D 计分、六角旋转、地形连通、自然标记与库存守恒、过度繁衍、严格命令校验、超时和恢复、1/2/4 人完整对局、AI 与命令重放一致性。`internal/plugins/cascadia`、Gateway 和 RPC 检查通过；Cascadia 的注册表 AI 身份子项通过。工作区同时开发的 Ark Nova 在一次全注册表检查中缺少 AI 名称测试配置，这不影响上述 Cascadia 专项结果。

浏览器在 320×568、390×844、1440×900 使用实际插件完成 20 手真人操作、60 手 AI 操作、最终结果、下一局准备房和只读回放。布局矩阵与构建证据在前端 `.artifacts/cascadia-*`，详见 UI 适配文档。测试 HTTP 账号、房间和历史由固定响应提供，WS 命令、AI、库存、计分与终局由真实本机引擎处理；尚未验收生产 HTTP/RDS/多浏览器好友网络旅程。

发布脚本、CI/部署矩阵、Compose 独立 A/B 槽位、环境变量示例与版本校验均已接入 Cascadia。发布组件识别和槽位脚本测试通过；配置使用占位值的静态解析，不读写生产密钥或 RDS。本机没有 Docker Compose，未执行 Compose 展开校验。实际上线需使用生成的客户端并发布 Gateway、平台 RPC、RoomHost 和前端，按共享槽位流程激活。

生产构建的 14 项浏览器验收与自然标记专项均通过；标记专项实际获取两枚，再以自由组合和重抽各消耗一枚，重抽保持手数和盘面不变。
