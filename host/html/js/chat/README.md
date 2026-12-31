# CH4 对话页前端（chat）

> 定位：对话页前端的**唯一实现处**——契约 **chat 快照协议 v2**（`design-ch4-protocol.md` §十二）的前端侧。
> 结构口径：**素材（渲染）与主干（时序）分离**——素材零全局状态、零网络；挂载 / 排序 / 跟随 / 指令归主干。
> 加载入口：`../chat.html` 的脚本清单（顺序即依赖）；本目录不自行启动。

---

## 一、目录结构

| 目录 | 内容 |
|:--|:--|
| `lib/` | 渲染共用件（9 件）——DOM 构造 `el`/`elText` / 格式化 `fmtCount`（**统计数字统一入口**：两位小数 + K/M 进位，M 为最大单位）·`fmtMs` / MD 渲染 / 图片包裹 / 按压判据 / 工具骨架 / 兜底件 `fallback`（未识别 type · 渲染异常——两区共用） / **命令解码 `cmd`（PS 意图）** |
| `blocks/` | 持久块型 8 类（persist——`gap_text` 与 `text` 视觉同形，收包即归一为 `text`，见 §二）+ 流式件 2 个（live 的 `replysse` / `thinksse`；`toolrun` 复用持久区工具卡渲染件） |
| `state/` | **state 段投影——各投影件 + 分发表**（A194 完成）：`status.js`（六态状态条——容器唯一写者）· `info.js`（顶栏信息位）· `meta.js`（会话标识——浏览器标题 + 左上角 `#chatTitle`）· `note.js` · `delay.js` · `pending.js`（插话队列——内核 `_pending` 队列投影，含 QQ / 指令 / 定时等非前端来源）· `conn.js`；`registry.js` 的 `STATE_DECL`（投影件 → 消费字段 / 输出面 / 入口的唯一映射处）+ `stateProjectAll()` 整段分发 |
| `fx/` | **独立功能——每功能一件 + 声明表**（A176 归位）：`pet`（桌宠）· `scroll`（滚动带）· `cmd-intent`（命令解码显示）· `controls`（按钮态）· `live-stats`（流式统计行——开关上方 line / char / spd）；登记在 `fx/registry.js` 的 `FX_FEATURES`（名称 / 输入源 / 输出面 / 启动入口），启动由 `fxBoot()` 统一执行 |
| 主干 | `registry.js`（**块声明表 + 映射表**——A178 起不兼实现）· `persist.js`（持久区）· `stream.js`（**流式呈现机制**——前缀增量 + 打字机 + 跟随 + 段期光标，整套效果单点承载）· `live.js`（临时区）· `state.js`（状态投影——**整段覆盖 + 按分发表分发薄层**）· `main.js`（收包入口 + 公共小件：信息位单点 `chatInfoSet`——**state 段专属**）· `input.js`（用户出口） |
| 面板与侧翼 | `note.js`（Note 面板——气泡 + 弹层；完成态展示窗口：`justCompleted` 首帧起 10 秒，到点置 `noteDoneExpired` 回落「Note · 空」，后续 state 帧不重开）· `delay.js`（定时面板——列表 / 倒计时 / 改时刻）· `paste.js`（图片粘贴上传 + 待发区）。Note / 定时两枚气泡在左预留带竖排（`#noteWrap` fixed，与视图模式 / 展开思考 / 跳底同列，弹层改右侧弹出） |

---

## 二、块型 ↔ 文件（契约 §12.5）

**形态**列 = 该 type 的行形态（气泡 `.chat-bubble` / 朴素件 `.chat-plain`）。
🔴 **块声明的唯一处 = `registry.js` 的块声明表 `BLOCK_DECL`**（每 type 一行：`form` 形态 / `row` 行语义类 / `tick` 滚动带刻度角色 / `body` 块体语义类）——渲染函数经 `formClass(type)` 取形态、`bodyClass(type)` 取块体（形态 + 语义）、`blockRow(type)` 取行容器（含 `data-type`），滚动带经 `data-type` 查 `tickRole(type)`；均不自持类名字符串。改形态或语义 = 改表一行（A179 收口）。本表仅作可读快照。

### persist 类——条目 `{ type, ts, msgIndex, round, payload }`

| type | 文件 | 渲染函数 | 形态 |
|:--|:--|:--|:--:|
| `user` | `blocks/user.js` | `buildUserBlock(payload)` | 🫧 气泡 |
| `systemautomessage` | `blocks/systemautomessage.js` | `buildSystemAutoMessageBlock(payload)` | 🫧 气泡 |
| `text` | `blocks/text.js` | `buildTextBlock(payload, item)` | 🫧 气泡 |
| `reason` | `blocks/reason.js` | `buildReasonBlock(payload)` | 🫧 气泡 |
| `toolcard` | `blocks/toolcard.js` | `buildToolBlock(payload)` | 🫧 气泡 |
| `retry` | `blocks/retry.js` | `buildRetryBlock(payload)` | 🫧 气泡 |
| `error` | `blocks/error.js` | `buildErrorBlock(payload)` | 🫧 气泡 |
| `inject_report` | `blocks/inject-report.js` | `buildInjectReportBlock(payload)` | 🫧 气泡 |
| `roundsum` | `blocks/roundsum.js` | `buildRoundSumBlock(payload)` | 🫧 气泡 |

### live 类——段 `{ type, context }`（A196 状态投影——两个字符串，整段覆盖）

| type | 渲染 | 形态 |
|:--|:--|:--:|
| `replysse` | `liveReplySse({ text: context })`（`blocks/reply-sse.js`）——该流当前全文；**挂流式呈现机制**（`stream.js`——前缀增量 + 打字机 + 面板跟随 + 段期光标） | ▬ 朴素 |
| `thinksse` | `liveThinkSse({ text: context })`（`blocks/think-sse.js`）——该流当前全文；**挂流式呈现机制**（同上；写入点 = 块体内首个文本节点，§12.5 呈现口径） | ▬ 朴素 |
| `toolrun` | `context` = 未完成工具卡**数组 JSON**，由 `live.js` 逐卡调 `buildToolBlock(card, null, 'toolrun')`（第三参 = 行身份；复用 `blocks/toolcard.js`，两区同源） | ▬ 朴素 |
| `empty` | 不产元素——面板空态（链路正常、内容为空） | — |

**形态契约（2026-10-03 立 · 2026-10-05 改判 · 莎定）**——**persist 八类全部气泡**（`.chat-bubble`：底 + 描边 + 圆角 + 内边距）；**live 三件朴素**（`.chat-plain`——面板自身即泡，内部件不再套壳）。类别区分由**描边色**承担（色相 = 语义，与状态条 / 滚动带刻度同源）；底色四档不新增令牌：内容类 `--ch-bg-panel` · 过程类 `--ch-bg-sunken`（reason）· 系统类 `--ch-bg-faint`（retry / error）· 注入报告 `--ch-note-bg`；**`inject_report` 与 `roundsum` 描边同为淡紫**（`--ch-state-all`）。
间隙文本（后端 type `gap_text`）与 `text` 视觉同形——前端收包即归一为 `text`（`persist.js::TYPE_ALIAS`）；后端保留该 type，供 QQ `/last` 与会话存档区分。

**节点操作条（P6b · 2026-10-06 复归 · 2026-11-15 v9 扩至全部视图）**——`⟲` 回滚 / `✎` 编辑 / `⧉` 分支（`session.rollback <msgIndex>` · `session.edit*` / `session.editreason*` · `session.fork <名> <msgIndex>`）；入口判据 = 块级 `msgIndex ≥ 0`（非前文派生块按 `ts` 走 `session.rollbackat`）；指令走指令总线 `postCommand`（出口面），投递回执走桌宠气泡 `warn`（通知面）。渲染件**第二参 `item`** = 整条条目——块级字段取用口（挂载入口 `persist.js::persistRender`）。**v9**：替代视图全档也挂（filter 档由块渲染自带；`vmRenderCmd` 每条 item 一个 `.vx-cmd-item` 锚点；台账 / 轮览 / 表格 / 简报行挂所属 item）——`appendNodeActions(container, item, opts)` 第三参 `opts.edit === false` 关编辑（裁剪渲染面：终端只显示代码段 / 首行，聚合行是派生量，编辑会把裁剪文本回写成全文）；终端档编辑目标由渲染面标 `data-vm-edit`（`❯` / `⏺` 前缀改 CSS 伪元素，编辑文本不含装饰）

---

## 三、主干职责（对接契约）

| 件 | 职责 | 契约依据 |
|:--|:--|:--|
| `main.js` | 单一应用入口——一个 SSE 流收包 → `chatOnFrame` → 三段各归各位（**无事件分派 / 无键算术 / 无配对 / 无排序**）；滚动跟随；公共小件（信息位单点 `chatInfoSet`——**富文本分片载荷**，2026-10-06） | §12.1 / §12.3 |
| `state.js` | state 段**整段覆盖 + 按表分发薄层**（分发表见下行） | §12.2 ① |
| `state/registry.js` | state 段分发表 `STATE_DECL`——投影件 → 消费字段 / 输出面 / 入口的**唯一映射处**（字段面 = 表内 `fields` 并集须**覆盖**后端清单，A201）；无入口时出声、单件异常隔离；新增字段 = 加一件 + 表加一行 | §12.2 ① |
| `persist.js` | 持久区——`full` 清区重绘 / `append` 逐条追加；不判流式结束、不判换手。**2026-11-15 v6**：`roundsum` / `roundsummary` 不挂 DOM（用户要求——哪怕「全部」里也不显示；数据仍进 `vmItems`，`persistAutoSwap` 照旧切回输入态）。**v7**：每个持久块落地时调 `vmAltLiveSeal`——同段实时块同步退场（reason→thinksse / text→replysse），修「两段重合再塌成一段」 | §12.2 ② / §6.1-D |
| `stream.js` | **流式呈现机制**（整套效果的单点承载处）——前缀增量 + 打字机走步（标称 60 步/秒 · 窗口 220ms · 走步容差）+ 容器贴底跟随 + 段期光标；挂载面 `STREAM_TYPES`（thinksse / replysse） | §12.5 呈现口径 |
| `live.js` | 临时区——挂载件交 **stream.js**，其余件整体替换（清区重绘）；live 段 type 写 `#chatinput` 的 `data-live`（态色单一色源） | §12.2 ③ / §12.5 |
| `registry.js` | type → 渲染函数映射 + **块声明表 `BLOCK_DECL`**（形态 / 行语义类 / 刻度角色 / 块体语义）+ 六态元信息 `RUN_PHASES`——**前端唯一扩展点**：新增块型 = 后端加 type + 本表加一行（渲染函数 + 声明）+ 一个渲染函数；类名一律经 `formClass(type)` / `bodyClass(type)` / `blockRow(type)` 取用 | §12.5 |
| `input.js` | 用户出口——发送 / 停止 / 继续 / 新会话 / 刷新 / 临时区切换（输入框 ↔ 面板**同区域互斥**；2026-11-15 起 user 块**不再自动跳流式**——流式区只由开关进入）+ **视图模式引擎**（`VIEW_SPECS` 26 档 / 面板 `#chatViewPanel` / 快捷键 Alt+V · 1–9 / 行标记 `vmDecorateRow`（含 Think 代码段 `.vm-code` 判据） / 切换 `viewModeSwap`）+ **左预留带竖排定位**（`coreToggleLayout`：视图模式 → 展开思考 → Note → 定时 → 跳底，逐件串联实测高度）+ **浏览态留存**（视图模式 `chat.viewMode`（2026-11-15） / Think 折叠开关 `chat.thinkCollapse`（默认展开；替代视图同批重绘跟随） / 输入草稿 `chat.draft`，刷新恢复；旧键 `chat.coreOnly` 只读迁移）。**2026-11-15 v6 · 终端输入条**：代码 / 代码+工具档 `body.vm-cmd`——大输入框整块让位，底部一行 `❯` 提示符 + `#chatCmdInput`（Enter 发送 / Shift+Enter 换行 / 随内容增高 / ■ 停止 + ⏎ 发送）；`cmdbarSync(on, wasCmd)` 切档迁移草稿（唯一源仍是 `#chatSendInput` / `draftSync`）——**v11b 修复**：搬移判据加 `wasCmd`（只有真从终端档切走才把一行条内容搬回大框；旧实现无条件覆盖，非终端档互切时空条会把大框清空、随后注入报告块重绘触发 `mountPrefillApply` 预填并写盘 → 切视图丢输入 / 关页重进也丢），`chatSendFrom` 为两处输入面共用发送实现。**2026-11-15 v8**：`spec.cmd` 决定 `body.vm-cmd`；视图按钮支持 `spec.short`（窄按钮短名 + `title` 全名）。**2026-11-15 v10**（用户要求「四个代码模式合并为一个按钮」）：终端风格四档合并为一档 `code`（`spec.toggles`）——三项开关 `[工具][首行][猫回复]` 的状态在 `vmCodeOpts`（落 `chat.codeOpts`，三位串如 "110"；全开即删键），存量旧 id（codetool / codetoolhead / codetoolheadfmt）在 `viewModeSwap` 入口按原组合迁移（`VM_LEGACY_CODE_VIEWS`）；面板 31 档 → 28 档。**2026-11-15 v11**（用户要求「报告面删纯文本和表格；排查面把完整放最上面」）：删 `plain` / `tables` 两档（连带 `vmRenderTables` / `vmExtractMdTables` 与 `.vx-tbl-*` 样式）→ 26 档；`full` 提到排查面首位；`viewModeRestore` 遇已删档的存量键 → 回落「全部」并清键（不留无效值） | §12.2 ③ |
| `view-alt.js` | **视图层适配器**（2026-11-15）——非「全部」视图的渲染器族 + 持久条目缓存 `vmItems`：filter 档复用块渲染函数输出气泡流（`rows` / `need` / `lastRound` 过滤，块内 `.vm-md-code` 收放代码）；rebuild 档用表格 / 时间线 / 文档流重排（台账 / 轮览 / 改动清单 / 统计 / 文本流 / **完整前文** / **环境**）。2026-11-15 v2：Think 代码段提取（`vmExtractThinkCode`——围栏块 + 松散代码段 + 注释行；行内代码剥离、单行散段丢弃防误判）+ `vmRenderThinkCode` 只渲染代码段（代码 / 代码+工具 / 改动面）；改动面 / 文件面补 `.vm-say`（💬 / 💭 摘要行）与 `.vm-receipt`（↩ 回执首行）。**2026-11-15 v4**（代码档三改）：① `vmExtractMdCode` 放宽为与 Think 同判据（正文里无围栏的缩进代码 / 注释行也进；正文模式把 `# ` 行当 markdown 标题）② `vmRenderCmd` 加 user 分支（`❯ …`——代码两档留例外，用户输入可以进来；2026-11-15 v7 去掉「你」标签）③ 代码档流式改 `vmCmdLivePaint` / `vmCmdLiveClear`——流式代码段直接长进正式区（与完成态同形 `.vx-cmd-code`，逐段追加 / 末段逐字增长 / 尾标闪烁光标 + 段数 + 用时），不再建 `.vm-live` 监视块。**只渲染当前这一种视图**——切走即清空、切回 / 新块到达防抖重绘。**2026-11-15 v6**：① 回复进代码两档白名单——`vmCodeRuns` / `vmCodeRunsCached` 把正文按「代码段 / 叙述段」有序切开（与 `vmExtractThinkCode` 同判据、同一行号区间），叙述行以 `⏺` 起头原样平铺（`vmExtractMdCode` 零引用已删）；流式同理（`vmCmdLivePaint` 收 runs，kind 变化才换节点）② 改动统计 / 文件统计 / 改动清单的目标改由 `vmToolTarget` 按工具语义提取（path / src → dest / left ↔ right / paths / dir 标目录 / 配置键与库条目不是路径），`vmPathNorm` 归一（反斜杠 / 盘符 / 尾斜杠），表格全路径展示（`.vx-path`）、文件分布全量列出、卡片拆「文件 / 目录 / 其它」③ 完整前文补「未入档（下一轮将发出）」——`vmFullCtxPending` 取最后一条 user 之后的本地 text 块，`vmFullCtxHasReply` 按前 40 字在留档尾部 6 条 assistant 去重。**2026-11-15 v7**：① 用户输入去「你」标签（`❯ …`，多行续行缩进 2 格）② Think 无代码段时露首行（`vmThinkHead`——首行 <10 字露两行，第二行为空则找下一非空行），有代码段仍只放代码；流式同口径（`vmCmdLivePaint` 收 `think` kind，`vx-cmd-say dim vx-cmd-think`）③ 持久块落地即收口同段实时块（`vmAltLiveSeal`——reason→thinksse / text→replysse，append 路同任务重绘），修「一段输入完后相同段出现又很快消失」④ 迟到 / 同批回放的 `live.thinksse` 在 `liveApply` 早退（`thinkSealedCovered`），不复活主消息流与替代视图的实时段。**2026-11-15 v8**：① code / codetool 恢复 Think 只放代码（首行只在 `spec.thinkHead` 档显示）② 新增 `codetoolhead`（+首行）与 `codetoolheadfmt`（+首行+格式化猫回复）——spec 开关 `withTools` / `thinkHead` / `fmtReply`；格式化档的 text 走 `persistRender`（全部视图同款气泡 + Markdown），`.vx-cmd-md` 关重绘动画。**2026-11-15 v9**（用户要求「其他视图也要回滚 / 编辑」）：① 替代视图不再抑制节点操作条（`vmRenderStream` / `vmAltAppendItems` 去掉 `nodeActionsSuppressed`）② `vmRenderCmd` 每条 item 一个 `.vx-cmd-item` 锚点（user / text 可编辑——`data-vm-edit` 正文容器；reason / toolcard 只挂回滚）③ 台账 / 轮览 / 表格 / 简报行挂所属 item 的回滚（`opts.edit === false`）④ `❯` / `⏺` 前缀改 CSS 伪元素（`.vx-cmd-user::before` / `.vx-cmd-reply::before`），实时行（`vmCmdLivePaint`）同口径 ⑤ 操作条随 `#chatViewAlt` 滚动收起、全量重绘前先摘浮层。**2026-11-15 v10**（用户要求「四个代码模式合并为一个按钮 + [工具][首行][猫回复] 默认全开、点一下关掉、实时刷新」）：① `vmCmdBar` 开关行（三枚 `.vx-cb-btn`，开 = 高亮 / 关 = 暗淡，sticky 贴容器顶；挂在 `.vx-wrap` 之外——`vmCmdLivePaint` 的空态清区不会带走它）② `vmRenderCmd` 三项改读 `vmCodeOpts`（仅 `spec.toggles` 档）——工具 = `withTools` / 首行 = `thinkHead` / 猫回复 = `fmtReply`；点一下即 `vmCodeOptsSave` + `vmAltReset()` 立即重绘（实时刷新，不等 80ms 防抖）③ `vmAltLivePaint` 与持久面同源读开关（关掉工具即不显示「运行中」工具行、关掉首行即不露实时首行）④ **样式清理**：`.md-block > *:not(.vm-md-code)` 这条 filter 档隐藏规则从 `[data-view="code"]` / `[data-view="codetool"]` 上摘掉、只留 `diffs`——code 是 rebuild 档，命中会把「猫回复」气泡里的叙述 / 标题 / 表格整段吃掉（回归锚 = `chat-viewstate` 的「样式清理」用例）。**2026-11-15 v11**（用户报「完整不是实时追加，只在切到该视图时显示一次」+ 报告面删档）：① 完整档缓存判据从「30 秒 TTL」改为**内容指纹** `vmItemsSig`（本地条目数 + 末条类型/长度）——指纹未变直接复用缓存（切档不闪、不重复请求），变了先画旧快照当底图（尾部「未入档」条按本地条目算，新回复立刻可见）再走延时确认 ② 新增 `vmFullCtxSchedule` / `vmFullCtxFetch` / `vmFullCtxRepaint`：两次拉取最小间隔 1.2s（`VM_FULLCTX_MIN_GAP`），新块密集到达只合并成一次请求；回来按用户滚动位置决定跟随还是保持 ③ 删 `vmRenderTables` / `vmExtractMdTables`（表格档下线——零引用清理） | §12.2 ② |

**帧形**（后端 `ViewBus`）：全量 `{v:2, state, persist:{mode:"full",items}, live:{type,context}}` · 追加 `{persist:{mode:"append",items}}` · 变化增量 `{state:{…整段…}}` / `{live:{type,context}}`；无事发生零字节。

---

## 四、边界

- **不含**：面板面（`../app.js` · `../panel*.js` · `../index.html`）· 两页共用件（`../ui-common.js`）
- **独立功能归位 `fx/`**（A176——独立功能面）：桌宠 / 滚动带 / 插话队列 / 命令解码显示 / 按钮态各一件 + 声明表 `fx/registry.js`（登记 = 契约 §12「独立功能面」节）；面板与出口面（`note.js` / `delay.js` / `paste.js`）留主干层；转移清单与要点 → `design-ch4-frontend-rebuild_log.md` 阶段 3 §侧翼件清单
- **显示面归属**（契约 §12.7 · A179 收尾；2026-10-06 A201 改写；2026-12-31 信息位改版）：顶栏信息位 `#chatInfo` = **state 段专属**（前文长度 / 字符数 / 缓存 输入总量与命中量 / 会话命中率 / 上次调用命中率）；左上角 `#chatTitle` 与浏览器标题 = `meta.displayName`（`state/meta.js`）；前端提示与告警 → **桌宠气泡** `chatPetSay`（通知面，TTL 自动消失），两者互不覆盖
- **测试**：`../tests/`（vitest；对话面用例随重构销毁，面板面用例保留）
