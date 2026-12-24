# 7 Wonders Duel 基础版接入

用户确认范围：经典基础版完整接入，在线双人和 AI；无 Pantheon / Agora 扩展。

## 服务与复用

`cmd/roomhost-sevenwonders` 只导入 `internal/plugins/sevenwonders.Definition()`，使用共享 RoomHost 的身份、准备、AI 席位、命令日志、staged state、epoch fence、ACK、恢复、下一局、历史与物化回放。中心服务只增加生成协议适配，不导入具体引擎。新游戏不用独立数据库，也不修改 Auth。

`sevenwonders-v1` 是引擎兼容契约，回放 schema 为 1。IDL 的 command / room view / metrics / replay union 追加字段，不重排已有字段号。Go 客户端由 Kitex 生成，浏览器协议由 pam-generate 生成。

## 权威引擎

代码按 catalog、状态 / codec、规则、AI、视图、历史拆分。经典牌库含 73 张建筑 / 行会、12 座奇迹、10 枚进步。I / II 各从 23 张中移除 3 张；III 从 20 张普通建筑移除 3 张再加入 7 张行会中的 3 张。随机种子与计数持久化，客户端缺省种子不能用于启动。所有随机准备由服务端执行，AI 不读取未翻面的建筑、未来时代或盒内标记。

阶段：准备 → 入场 → 奇迹选秀 → 建造；科技配对、特殊奇迹和时代先手是独立决定阶段；即时霸权或第三时代末进入终局。两组奇迹分别按 A–B–B–A / B–A–A–B 分配。每个决定携带 turnNumber，过期决定、错误行动者、覆盖牌、金币不足和非法目标被拒绝，失败命令不修改状态。

银行报价遍历自产任选资源的分配，结合交易优惠、建筑学 / 石工减免和连锁条件计算最低合法金币费用。仅棕色 / 灰色建筑提高对手购买价格；经济只收取购买资源的费用，不含固定金币成本。资源为持续产能，不是消耗物。

奇迹包含图书馆盒内三选一、陵墓免费建造弃牌、宙斯 / 大竞技场移除指定建筑、产能、军力、金币和额外回合；双方共最多七座。科技六种不同符号（包含法律）立即胜利；配对在有可选标记时触发领取。军事到 ±9 立即胜利，首次进入 ±3 / ±6 惩罚区丢失 2 / 5 金币。

文明积分从现存建筑、奇迹、行会、进步、军事、金币逐项计算，不依赖前端累计。行会按两座城市的较大数量计算，船主行会合并棕色和灰色后选择一座城市。每 3 金币计 1 分，军事领先计 2 / 5 / 10 分，数学每枚进步计 3 分。总分平局比较蓝色建筑分，仍相同共享胜利。

## 视图与运行

玩家 / 观战 / 回放只包含公开牌阵、公开城市、阶段与结果；未翻面的牌清空 ID，私有 seed / counter / decks 不进入视图。盒内图书馆选项仅发送给行动者。规则指令均有 60 秒时限，内部超时通过普通合法决定兜底；AI 使用公开合法选项评估。

A/B Compose slots、不可变镜像 workflow、版本检查、差异发布与 slot 参数已添加。上线时先启动 candidate RoomHost，再用现有 game-release 注册 `sevenwonders-v1`、人数 2、replay schema 1；RDS catalog 决定新房间流量。此改动尚未注册线上 catalog 或部署。

## 验证

规则测试覆盖初始化、非法命令原子性、73 / 12 / 10 数量、三时代随机准备、50 组种子的完整对局与每一步 codec 恢复比较、银行最优报价、经济、三种胜利、平局、私有视图、物化回放 golden 和单游戏 registry。RPC metrics 经过真实 Thrift 编解码，Gateway 验证 typed payload 和内部超时拒绝。

浏览器联调使用真实 Go 引擎执行两组奇迹选秀、真人指令和 AI 回合，覆盖 PC / 390px / 320px。开发 fixture 的布局验证与真实引擎联调分别记录；不把本机 harness 当作生产 RDS / NATS 全链路验证。

规则来源：[Repos 官方页面](https://www.rprod.com/en/games/7-wonders-duel)、[官方英文规则](https://cdn.svc.asmodee.net/production-rprod/storage/downloads/games/7wonders-duel/en/7du-rules-us-15990558193s5I6.pdf)、[官方辅助表](https://cdn.svc.asmodee.net/production-rprod/storage/downloads/games/7wonders-duel/en/7du-en01-helpsheet-15992105300NB8Y.pdf)。卡牌费用、连锁与 I / II / III 遮盖关系已直接查看规则书图表。

最终本地验证：后端全部 51 个测试包通过，前端 137 项相关测试通过，12 项浏览器回归通过，生产构建通过。Compose / workflow YAML 与 A/B 服务结构已验证；本机没有 Docker Compose，尚未执行容器实跑检查。
