# biliwatch —— B 站直播状态监控 → QQ 群播报

> 定位：轮询 B 站直播间公开接口，命中开播 / 下播跃迁时，经 **CH4 通道出口**（`POST /api/v1/channels/publish`）向配置好的 QQ 群推一条消息。
> 定位二：**独立常驻服务**——自带端口与配置页，不寄生 CH4 进程；CH4 只作消息出口，两者松耦合（CH4 侧零改动）。
> 形态参照：`tools/linux-see-window/`（同为零依赖常驻 + 单页界面）。**服务端 TS · 前端纯 JS。**

---

## 一、形态

| 项 | 值 |
|:--|:--|
| 服务端 | **TypeScript 直跑**——Node 原生类型擦除（`node server.ts`，需 Node ≥ 22.6；本机实测 v24.15.0），**无构建步骤、无产物目录** |
| 依赖 | 运行时**零 npm 依赖**（只用 `node:*` 内置模块）；`@types/node` 仅编译期类型，devDependency |
| 前端 | 单页纯 HTML + 原生 JS（零框架零依赖，`web/index.html`） |
| 端口 | **7901**（外围工具下行段；linux-see-window 占 7900） |
| 监听 | 默认 `127.0.0.1:7901`（本机测试）；`BW_BIND=0.0.0.0` 时靠来源白名单（localhost + tailnet）兜底 |
| 数据面 | 直读 `api.live.bilibili.com/room/v1/Room/get_info`——无需开发者资质、无需主播身份码 |
| 出口面 | CH4 通道播报端点（Bearer 通道 Key · 广播语义：白名单即目标集） |
| 状态面 | 自带配置页（`GET /`）+ 房间状态 + 事件流水；每 3 秒自刷新 |
| 单实例 | 端口占用即启动失败（`EADDRINUSE` → 退出码 2）——端口本身就是锁 |

**为什么服务端用 TS：** 本服务后续要接 B 站开放平台（弹幕 / 礼物 / 长连）与多平台取数，边界数据形状会持续变。TS 的价值在**边界声明 + 编译期自检**——外部回执（B 站 JSON、CH4 回执）全部显式建模，改字段时编译期即报。前端保持纯 JS：静态页无构建链，形态与 CH4 前端一致。

## 二、文件结构

```
tools/biliwatch/
├── server.ts        服务端（取数 + 状态机 + 出口 + HTTP 面 · TS 直跑）
├── tsconfig.json    工程口径（strict · noEmit · nodenext）
├── package.json     工程声明（type=module · scripts · devDeps: @types/node）
├── web/index.html   前端单页（配置 + 状态 + 事件流水，零框架）
├── data/            运行时数据（**不入库**）
│   ├── config.json  配置（含通道 Key）
│   ├── state.json   场次基线（跨重启保留）
│   ├── run.json     启动次数（第几次启动 / 首次启动时刻）
│   ├── events.jsonl 事件流水（追加 · 超 2 MiB 轮转 .1–.3）
│   ├── errors.jsonl 服务错误（追加 · 同上轮转）
│   └── sessions.jsonl 场次结束记录（追加 · 每场一行 · 不轮转）
├── tools/           一次性运维脚本
│   └── backfill-sessions.mjs  历史场次回填（events.jsonl → sessions.jsonl）
├── node_modules/    编译期依赖（**不入库**，按 package.json 复现）
└── README.md
```

## 三、快速开始（本机）

```bash
cd tools/biliwatch
npm install                                  # 只装 @types/node（编译期）
node server.ts                               # 前台常驻 → 浏览器开 http://127.0.0.1:7901
node server.ts --selfcheck                   # 自检：起服务 → 打自己的 HTTP 面 → 退出
node server.ts --selfcheck --room <roomId>   # 附一次真实取数探针（只读）
```

页面里填：**默认出口**（端点 + Key，未指定归属的房间走这里）· **通道清单**（每项一个 CH4「HTTP 注入通道」：备注 + 端点 + Key）· **房间**（房间号 + 备注 + 归属通道）。多个房间选同一通道即合流到同群；一房间一群则每房间一个通道。保存后点「立即检查」即可看到事件流水。

## 四、工程与校验（TS 工具面）

| 工具 | 入口 | 口径 |
|:--|:--|:--|
| `ts-check` | `tsconfig.json` | **唯一编译权威**——当前 0 错 0 警 |
| `ts-lint` | 同上 | 松散写法扫描；本工程有意项见下表 |
| `ts-format` | 同上 | 格式哨兵——当前 `changedFiles=0` |

**lint 有意项（非缺陷）：**

| 规则 | 条数 | 理由 |
|:--|:--|:--|
| `as-unknown-as` | 2 | 合并器的**形状认定出口**（`asConfig` 及递归点）——键集恒取自默认配置、值域由 `normalizeIncoming` 逐字段清洗，不做类型转换；代码注释已标理由 |
| `console-log` | 8 | 常驻服务的日志出口（前台可见性）；事件另落 `data/events.jsonl` |

**类型擦除的写法约束**（本工程遵守）：不用 `enum` / `namespace` / 构造器参数属性（需转换，擦除模式不支持）；ESM 走 `node:` 前缀 + `import.meta.dirname`（无 `__dirname`）。

## 五、出口链路（CH4 侧）

通道在 **CH4 控制台 → 配置页「HTTP 注入通道」区块**新建：绑定机器人 + 填「允许群」（填写项即播报目标集），**能力两项至少留一项**（`catKey` 可空 = 纯播报通道）。Key 明文只在新建 / 重置时显示一次，填进本服务即可。

```
POST http://127.0.0.1:8080/api/v1/channels/publish
Authorization: Bearer <通道 Key>
{"text": "..."}
→ 200 全部成功（delivered=N）/ 207 部分成功（逐群明细）/ 400 参数 / 401 Key 无效
   403 未配出口或白名单为空 / 404 群不可达 / 502 平台拒绝 / 503 停机态
```

🔴 群不在本服务配置里——**群由通道白名单决定**；服务只负责「什么时候发、发什么」。要换群改 CH4 侧通道，不动本服务。

### 多通道与房间路由

- **通道清单**（`publish.targets[]`）：每项 = 一个 CH4 通道（`id` / `note` / `endpoint` / `key` / `enabled`），Key 决定目标群集；`endpoint` 留空继承默认出口端点。
- **房间归属**（`rooms[].targetId`）：空串或 `default` → 默认出口；否则指向清单里的一项。
- **合流**：多个房间指向同一 `targetId` → 各自播报都进同一群（各发各的消息，不做内容合并）；一房间一群 → 每房间一个通道。
- **失败可见**：归属指向不存在的通道 → 该次播报落 `send-fail`（「归属通道不存在」），不静默回落默认出口；保存配置时同一情形也会告警，并把该房间回落默认出口（不留悬空引用）。
- 事件正文带通道标签（`通道「备注(id)」`）——多通道并行时一眼可辨投递去向。

## 六、状态机口径

- **场次键 = `live_time`（开播日期串）**——同一场次内恒定，天然去重（同场不重复报）。
- `live_status === 1` 视为开播；**`0`（未开播）与 `2`（轮播）一律视为非开播**。
- 跃迁 = 场次键变化：`'' → 日期串` 记开播；`日期串 → ''` 记下播（时长 = 检测时刻 − 场次起点）。
- 首轮只建基线不发消息；基线**落盘**（`state.json`），服务重启不重报、不漏报。
- `live_time` 是 **UTC+8 日期串**（未开播时恒为 `"0000-00-00 00:00:00"`），不是 Unix 时间戳——时长按 +8 手工解析，不依赖本机时区。
- 取数失败：指数退避（`intervalSec × 2^(n−1)`，上限 `backoffMaxSec`）并落 `check-fail` 事件——不静默。

### 场次记录（`data/sessions.jsonl`）

每场直播**结束**时追加一行——只记事实，与通知开关、出口开关、发送结果**无关**（关通知照样记）。

```json
{"type":"session-end","roomId":"3371237","url":"https://live.bilibili.com/3371237",
 "startedAt":"2026-12-04T02:00:00.000Z","endedAt":"2026-12-04T12:26:38.427Z",
 "durationSec":37598,"sessionKey":"2026-12-04 10:00:00"}
```

| 字段 | 含义 |
|:--|:--|
| `type` | 记录类型，本期恒为 `session-end` |
| `startedAt` / `endedAt` | ISO 8601（UTC）——开始取自 B 站 `live_time`，结束为**检测到**下播的时刻 |
| `durationSec` | 直播时长（秒）= `endedAt − startedAt` |
| `sessionKey` | B 站 `live_time` 原始日期串（UTC+8）——对账 / 去重用 |
| `roomId` / `url` | 房间号与直播间地址 |

**口径与限制：**

- 结束时刻精度受轮询间隔约束（误差 ≤ `poll.intervalSec`，默认 30 秒）——不是 B 站给的真实下播时刻（接口不提供）。
- 只记「既观测到开播、又观测到下播」的完整场次：服务首次启动时若已在直播，只建基线、不记录（起点未知）；一次轮询周期内开→下（错过整场）无记录。
- 起点缺失（基线异常）时按「未知起点」处理：`durationSec` 记 0，并在服务错误面出声。
- 文件只追加、不清空、无轮转——解析与保留策略后续再定。

## 六之二、周汇总段落（v1.4.0）

开播 / 下播正文下方自动附两行周统计——**统计只吃 `sessions.jsonl`**（不回头解析 `events.jsonl`）。

| 段 | 贴在哪 | 内容 |
|:--|:--|:--|
| `templates.weeklyLive` | 开播正文下方 | 上周 / 本周的**出勤率 + 平均开播时间** |
| `templates.weeklyOffline` | 下播正文下方 | 上周 / 本周的**出勤率 + 平均直播时长** |

**口径（四条硬规定）：**

| 项 | 口径 |
|:--|:--|
| 周边界 | **CST 自然周**：周一 00:00 – 周日 23:59 |
| 出勤 | 按**开播日**归日——只看开播不看结束（N 号开播、N+1 号结束算 N 号出勤）；一天多场只算 1 个出勤日 |
| 上周 | 出勤 `n/7` · 场均 = 总时长 / **有已结束场次的出勤日数** |
| 本周 | 出勤 `n/m`，`m` = 本周已过天数（含今天，周一 = 1）· 场均分母同上 |
| 统计范围 | **按房间切分**（v1.4.1）——每条播报只算该房间自己的场次；`/api/status` 顶层 `weekly` 是全房间合并总览，`rooms[].weekly` 与正文同源（同一函数、同一数据） |

**两个已知取舍：**

- **进行中的场次**：进出勤、进开播均值（开播时刻是已知事实），**不进时长**（结束未知，摊进分母会把均值系统性压低）。
- **平均开播时间**：按当日分钟数线性平均；样本极差 > 12 小时（作息跨昼夜）时不给均值，标 `—`——凌晨场会把均值拉到中午，宁可不出数。

**占位符：**

`{lastWeekRange}` `{lastWeekRate}` `{lastWeekAvgDuration}` `{lastWeekAvgStart}` `{thisWeekRange}` `{thisWeekDays}` `{thisWeekRate}` `{thisWeekAvgDuration}` `{thisWeekAvgStart}`

**开关**：`weekly.enabled=false` 或两个模板留空即不附；模板留空在配置写入时视为「不修改」，要停用请用开关。

**历史回填**（v1.4.0 之前上线的场次只留在 `events.jsonl`）：

```bash
node tools/backfill-sessions.mjs           # 干跑——只报将追加多少场
node tools/backfill-sessions.mjs --apply   # 真写（追加到 sessions.jsonl）
```

回填口径：起点取 `live` 跃迁的**检测时刻**（真实 `live_time` 未落 events，误差 ≤ `poll.intervalSec`）；`sessionKey` 由起点派生，记录带 `source: "backfill"`。**幂等**按「房间 + 开播日」去重，重跑不重复。默认只回填当前配置里的房间——调试场次不污染统计。

## 七、配置项（`data/config.json`，页面可编辑）

| 键 | 默认 | 说明 |
|:--|:--|:--|
| `rooms[]` | `[]` | `{ roomId, note, enabled, targetId }`——`note` 用于正文 `{name}`；`targetId` 空 = 默认出口 |
| `poll.intervalSec` | 30 | 轮询间隔（5–3600） |
| `poll.timeoutMs` | 10000 | 单次请求超时（1000–30000） |
| `poll.backoffMaxSec` | 300 | 失败退避上限（30–3600） |
| `publish.endpoint` | `http://127.0.0.1:8080/api/v1/channels/publish` | CH4 播报端点 |
| `publish.key` | 空 | 通道 Key；**页面留空 = 不修改**（防误清） |
| `publish.enabled` | true | 出口总开关——关 = 一切播报只落 `send-skip` |
| `publish.targets[]` | `[]` | 通道清单 `{ id, note, endpoint, key, enabled }`——`id` 为房间归属引用（字母 / 数字 / `_` / `-`，≤40 字符）；`endpoint` 空 = 继承默认端点；`key` 空或掩码 = 不修改 |
| `notify.onLive` / `onOffline` | true | 两类通知开关 |
| `templates.live` / `offline` | 见默认 | 占位符：`{name}` `{roomId}` `{title}` `{uid}` `{url}` `{duration}` |
| `templates.weeklyLive` / `weeklyOffline` | 见默认 | 周汇总两段（v1.4.0）——开播附「出勤 + 均开播」，下播附「出勤 + 场均」；占位符见 §六之二 |
| `weekly.enabled` | true | 周汇总总开关——关 = 正文不附（模板留空不算停用） |

## 八、HTTP 面

| 路径 | 方法 | 说明 |
|:--|:--|:--|
| `GET /` | — | 配置与状态页 |
| `GET /api/ping` | GET | `pong`（存活探针） |
| `GET /api/status` | GET | 配置（Key 只回掩码）+ 房间运行态 + 事件 + 错误 |
| `POST /api/config` | POST | 保存配置（字段级清洗，非法项出声不静默） |
| `POST /api/check` | POST | 立即检查全部启用房间 |
| `POST /api/test` | POST | 发一条测试消息（默认文案；可传 `{"text":"...","targetId":"..."}`——`targetId` 空 = 默认出口） |

## 九、验证判据

| # | 判据 | 面 |
|:--:|:--|:--|
| 1 | `ts-check` 0 错 0 警 · `ts-format mode=check` 零差异 | 编译层 |
| 2 | `node server.ts --selfcheck` 输出 `SELFCHECK_OK`，`/api/ping` 返 `pong` | 服务面 |
| 3 | `node server.ts --selfcheck --room <id>` 探针打印 `live_status` / `live_time` / `title` | 取数面 |
| 4 | 填 Key 后「发送测试消息」→ 页面显示 `sent`，目标群收到 | 出口面 |
| 5 | 主播真实开播 → 群里出现一条；下播 → 第二条（含时长） | 端到端 |
| 6 | 同一场次内多次轮询不产生第二条开播消息 | 去重 |
| 7 | 两房间指向同一通道 → 两次播报都带该通道 Key（同群）；另一房间指向别的通道 → 带另一 Key | 路由 |
| 8 | `/api/test {"targetId":"<不存在>"}` → 事件 `send-fail`「归属通道不存在」，不回落默认出口 | 失败可见 |
| 9 | 场次结束 → `sessions.jsonl` 追加一行（`type` / `roomId` / `url` / `startedAt` / `endedAt` / `durationSec` / `sessionKey`），且关通知、关出口时同样记录 | 场次记录 |
| 10 | `events.jsonl` 超 2 MiB → 轮转为 `.1`（主文件继续写新行），保留 `.1`–`.3` | 日志落点 |
| 11 | 一次投递后 `/api/status` 的 `targets[]` 显示该通道 `lastResult` / `okCount` / `failCount` | 状态可见 |
| 12 | 重启服务 → `starts` 递增 1，页面头部显示「第 N 次启动」 | 启动代际 |
| 13 | 开播正文下方两行周汇总（出勤 + 均开播），下播两行（出勤 + 场均） | 周汇总渲染 |
| 14 | `weekly.enabled=false` → 正文不含周汇总；`/api/status` 顶层 `weekly` 仍给聚合值 | 周汇总开关 |
| 15 | 回填后 `sessions.jsonl` 行数 = 应还原场次数；重跑 `--apply` 不追加 | 回填幂等 |
| 16 | 两房间各自开播 → 两条播报的周汇总互不影响（各房间只算自己房间的 `sessions.jsonl` 行）；`/api/status` 的 `rooms[].weekly` 与正文同源同一函数 | 周汇总分房间 |

## 十、已知限制

| 限制 | 说明 |
|:--|:--|
| 无历史曲线 | 只报「此刻」，历史看 `data/events.jsonl` |
| 无鉴权 | 默认只绑 127.0.0.1；对外暴露时必须走 tailnet 白名单 |
| 群不可自服务选择 | 群由 CH4 通道白名单决定（设计如此——主体授权在 CH4 侧） |
| 轮播语义 | `live_status=2` 按非开播处理（`1→2` 记一次下播） |
| 周汇总按房间不合并 | 两房间指同一通道（同群）时，两条播报各带自己房间的统计；全房间合并口径只在 `/api/status` 顶层 `weekly` |
| 周汇总的历史起点 | 场次记录随 v1.3.0 上线，之前的场次靠 `tools/backfill-sessions.mjs` 从 `events.jsonl` 回填；`events.jsonl` 轮转会丢早期行，早期历史越早回填越全 |
| Node 版本 | 类型擦除需 Node ≥ 22.6（否则 `server.ts` 直接跑不起来） |

## 十一、与 linux-see-window 的差异

| 项 | linux-see-window | biliwatch |
|:--|:--|:--|
| 语言 | 纯 JS | 服务端 TS（直跑）· 前端纯 JS |
| 数据源 | 本地 `/proc` 只读 | 外网 B 站公开接口 |
| 写面 | 无（纯只读） | 配置落盘 + 事件流水 |
| 出口 | 无 | CH4 通道播报 |
| 端口 | 7900 | 7901 |

## 十二、Linux 部署

> 本服务属**外围独立服务**——不走 CH4 宿主产物链（`publish-linux` / `push-app` / `take-app`），只走源码同步 + systemd 托管。

| 步 | 在哪 | 动作 | 判据 |
|:--:|:--|:--|:--|
| 1 | 开发机 | 改源码 → `git push` | 提交进 Gitee |
| 2 | 服务器 | `sudo git -C /cathome4/mau pull` | HEAD = 本地 |
| 3 | 服务器 | `sudo bash /cathome4/mau/tools/biliwatch/deploy/install.sh` | 6 步全过 · `active` · `curl 127.0.0.1:7901/api/ping` 返 `pong` |
| 4 | 服务器 | 建通道取 Key（CH4 控制台）→ 填入 `http://<tailnet>:7901/` | 群收到测试消息 |

🔴 **前置一：Node 必须带 TypeScript 支持。** `apt install nodejs` 装的 Ubuntu 包是 `+dfsg` 构建，**不带** TS 支持——实跑报 `ERR_NO_TYPESCRIPT`（版本号够也不行）。装官方构建（NodeSource / 官方 tarball）。`install.sh` 以「实跑一个 `.ts` 探针」为判据，不靠版本号推断。

🔴 **前置二：路径可访问性。** 服务以 `cathome` 用户运行，路径上每一级都要有**搜索权**（`x`）。`/cathome4` 若为 `750 root:root`，服务会在 `chdir` 阶段被拒（`status=200/CHDIR`）。已置 `2751`（other 仅 `x`，不可列目录）——两个 `tools/` 服务共用此前提。

**unit 与 linux-see-window 的差异：**

| 项 | linux-see-window | biliwatch |
|:--|:--|:--|
| `ReadWritePaths` | 无（纯只读） | `…/data`（`ProtectSystem=strict` 下唯一可写面） |
| `IPAddressDeny/Allow` | 有（本机观测，不出网） | **无**——必须出站访问 `api.live.bilibili.com`；入站限制由应用层来源白名单承担 |

## 十三、排障与恢复

### 13.1 日志落点（出问题先看哪）

| 落点 | 内容 | 轮转 / 保留 |
|:--|:--|:--|
| `data/events.jsonl` | 一切事件流水（`live` / `offline` / `sent` / `send-fail` / `check-fail` / `config` …），每行一条 JSON | 超 **2 MiB** 轮转为 `.1`，保留 `.1`–`.3`，最旧丢弃（下一行写到新文件） |
| `data/errors.jsonl` | 服务级错误（`pushError`：状态写失败 / 日志写失败 / 场次记录异常等） | 同上规则 |
| `data/sessions.jsonl` | 场次结束记录（业务数据） | **不轮转、不清空** |
| systemd journald | `console.log` / `console.error`（进程启动、事件同步回声） | 由 journald 管，`journalctl -u biliwatch -n 200` |
| 状态页 | 最近 40 条事件 + 最近 20 条错误（内存，重启清空） | — |

> 日志写失败不静默：走 stderr（进 journald），不进 `errors.jsonl`（避免 `pushError` 递归）。

### 13.2 状态可见

`GET /api/status` 与页面：

- `startedAt` / `starts` / `uptimeSec`——本次启动时刻、**第几次启动**、已运行时长。频繁重启看 `starts` 涨得快不快。
- `targets[]`——每个通道（首项恒为默认出口）：`lastSentAt` / `lastResult`（`sent` / `sent-partial` / `send-fail` / `send-skip`）/ `lastDetail` / `okCount` / `failCount`。页面「通道状态」卡同源。
- `rooms[]`——每房间取数状态、归属通道、失败计数。
- `errors[]`——内存中最近服务错误。

### 13.3 四类现象怎么处置

| 现象 | 先查 | 处置 |
|:--|:--|:--|
| 群里没收到消息 | 状态页「通道状态」`lastResult` → `events.jsonl` 里同刻 `send-*` → CH4 侧 `mention-out.jsonl` | 「已跳过」= 出口总开关或通道开关关了 / 未配 Key；「失败」按 `lastDetail`（401 Key 错 · 403 白名单空 · 502 平台拒 · 503 CH4 停机）逐项修，修好点「发送测试消息」复验 |
| 该报没报（漏场次） | `events.jsonl` 的 `check-fail` 与 `baseline` | 取数失败会指数退避并出声——B 站接口异常或网络断；恢复后自动继续。若服务首次启动时已在直播，只建基线不报（设计如此） |
| 重复报 / 乱报 | `state.json` 的 `sessionKey` | 场次键 = `live_time`，同一场次不重复；若基线被手工改坏，删 `state.json` 对应房间项让下一轮重立基线（会漏掉那一场的跃迁） |
| 服务反复重启 | `starts` 与 `journalctl -u biliwatch` | unit 已配 `Restart=on-failure`（3 秒）/ `MemoryMax=200M`；先看 journald 里的异常堆栈与 OOM 记录 |

### 13.4 恢复口径（明确不做的事）

- **发送失败不重投**——CH4 挂掉时这一条就是丢了，代价写在 `send-fail` 事件里。服务不设待发队列：**通道稳定性是 CH4 的事，服务这边只保证「问题当场可见」**。
- 不改 `sessions.jsonl` / `events.jsonl` 历史；要重来就换通道或改配置页。
- 服务不自动改配置、不自动重置基线。
