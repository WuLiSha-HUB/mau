# A444 — py 存量缺口清单（按 §五 现行口径）

> 生成：2026-12-12 · 设计依据 `design-ch4-py-tools.md` §五（2026-12-12 莎裁定稿：生态工具显式配置，不自造规则）+ §七 ⑤
> 判据来源：mypy（R1）· `ruff check`（R6–R9 + S 安全族）· `ruff format --check`（R10）· `py-docstring`（R5）
> R2 / R3 / R4 **已退役**（§5.4）——不自研 `ast` 检查项；曾用于探测的 `pystd/scan.py` 已删（软删入回收站）
> 明细数据：`mau:tools/pystd-report.json`（2026-12-12 一次性实测，R1 为 `--strict` 口径；本文 R1 按 §5.2 重测）

---

## 一、扫描面与复跑命令

| 项 | 值 |
|:--|:--|
| 扫描根 | `mau:tools` |
| 存量文件 | 9 个（`asr/asr.py` · `asr/loop_check.py` · `db/l3_verify.py` · `pet/convert_pet.py` · `pet/match_pet_seam.py` · `pet/verify_frontend.py` · `py/pytools_service.py` · `pyprobe/probe.py` · `tokencount/tokencount.py`） |
| 语法层 | `py-check` 9 文件 0 错误（全部可编译） |
| 基线参照 | `py/pytools_service.py`（规范新写）R1 / R5 / R6–R9 / R10 全绿——缺口来源是存量脚本早于规范，不是规范不可执行 |

**复跑命令（全部生态工具原生命令，无自研脚本）**

```
# R1 类型（倒置严格度）——cwd = mau:tools
python -m mypy --check-untyped-defs --no-error-summary <files>
# R6–R9 + S 安全族
ruff check --select E,W,F,I,N,UP,B,SIM,C4,RUF,PERF,BLE,S --ignore RUF001,RUF002,RUF003,E501,S101 --target-version py312 .
# R10 格式
ruff format --check .
# R5 docstring（宿主工具）
py-docstring mau:tools
```

---

## 二、总表

| # | 规则 | 档 | 判据工具 | 缺口 | 涉及文件 |
|:--:|:--|:--:|:--|--:|:--|
| R1 | 类型注解 | 红线 | mypy（倒置严格度） | **12**（10 真 + 2 环境性） | 5 / 9 |
| R2 | Protocol | **退役** | — | — | — |
| R3 | frozen dataclass | **退役** | — | — | — |
| R4 | Enum | **退役** | — | — | — |
| R5 | docstring 段完整 | 提示 | `py-docstring` | **39** | 8 / 9 |
| R6 | 命名规范 | 红线 | `ruff N` | 0 | — |
| R7 | 导入排序 / 未用导入 | 红线 | `ruff I` / `F` / `E401` | **5** | 4 |
| R8 | 盲异常 | 红线 | `ruff E722` / `BLE001` | **4** | 3 |
| R9 | 现代语法 | 红线 | `ruff UP` | **28** | 7 |
| R10 | 格式统一 | 红线 | `ruff format --check` | **9 / 9 全红** | 9 |
| **S** | 安全族（§5.3 新增） | 红线 | `ruff S`（flake8-bandit） | **3** | 3 |

**口径变更说明（2026-12-12）：** R1 由 `--strict`（105 条）改为倒置严格度（12 条）。差别来自 `no-untyped-def` 39 + `no-untyped-call` 46 两类——前者是「加注解」的工作量，后者是补注解后的雪球副产品；倒置严格度只查**已注解函数体内的错**，先抓真 bug，注解随改造推进。

---

## 三、逐条明细

### R1 — 类型（12 条，倒置严格度）

| 文件:行 | 码 | 现象 | 性质 |
|:--|:--|:--|:--|
| `db/l3_verify.py:51` | assignment | `TextIOWrapper` 赋给 `str` 变量 | **真缺陷** |
| `db/l3_verify.py:52` | attr-defined | 由此引发的 `"str" has no attribute "read"` | **真缺陷**（与上行同源） |
| `asr/loop_check.py:105` | assignment | `str` 赋给 `float` 目标 | **真缺陷** |
| `pet/convert_pet.py:110` | attr-defined | `Module has no attribute "LANCZOS"`（PIL 版本差异） | **真缺陷** |
| `tokencount/tokencount.py:30` | union-attr | `sys.stdout.reconfigure`（`TextIO` 无该方法） | 真缺陷雏形（`hasattr` / `isinstance` 守卫即可） |
| `db/l3_verify.py:20` | var-annotated | `rows` 缺元素类型 | 补注即可 |
| `pet/convert_pet.py:42` / `:44` | var-annotated | `TRIM` / `_FACTOR_CACHE` 缺元素类型 | 补注即可 |
| `tokencount/tokencount.py:107` / `:108` | var-annotated | `ids` / `pieces` 缺元素类型 | 补注即可 |
| `pet/convert_pet.py:28` · `pet/match_pet_seam.py:18` | import-untyped | scipy 无 stub | **环境性**——装 `scipy-stubs` 或在 overrides 里忽略，非代码缺陷 |

### R5 — docstring（39 条，提示档）

| 文件 | 条数 | 主要缺段 |
|:--|--:|:--|
| `tokencount/tokencount.py` | 9 | `Returns` / 整条缺 |
| `pet/convert_pet.py` | 7 | `Returns` · 3 个函数整条缺 |
| `pet/match_pet_seam.py` | 7 | `Args` / `Returns` · 1 个整条缺 |
| `asr/asr.py` | 5 | `Returns` · `recognize` 缺 `Args` |
| `asr/loop_check.py` | 5 | `main` 整条缺 |
| `pet/verify_frontend.py` | 4 | `Returns` · `main` 整条缺 |
| `db/l3_verify.py` | 1 | **模块级 docstring 缺失** |
| `pyprobe/probe.py` | 1 | `main` 缺 `Returns` |

### R7 — 导入（5 条）

| 位置 | 码 | 现象 |
|:--|:--|:--|
| `db/l3_verify.py:1` | E401 + I001 | 一行多导入且未排序 |
| `pet/convert_pet.py:21` | I001 | 导入块未排序 |
| `pet/match_pet_seam.py:14` | I001 | 同上 |
| `pet/verify_frontend.py:7` | I001 | 同上 |

### R8 — 盲异常（4 条）

`asr/asr.py:55` · `asr/asr.py:103` · `asr/loop_check.py:104` · `db/l3_verify.py:28`——全为 `except Exception`，需收窄到具体类型。

无 `E722`（裸 except）与 `except: pass`——P6 底线未破。

### R9 — 现代语法（28 条）

| 码 | 条数 | 现象 | 处置 |
|:--|--:|:--|:--|
| `UP031` | 21 | `%` 格式化 → f-string | 机械可改（部分需 unsafe-fix 人工确认） |
| `UP009` | 4 | 多余 UTF-8 编码声明 | 删行 |
| `UP015` | 3 | `open(..., "r")` 冗余模式 | 删参 |

分布（合计 28）：`pet/match_pet_seam.py` 6 · `tokencount/tokencount.py` 6 · `asr/asr.py` 5 · `asr/loop_check.py` 3 · `pet/convert_pet.py` 3 · `pet/verify_frontend.py` 3 · `db/l3_verify.py` 1 · `pyprobe/probe.py` 1。

### R10 — 格式（9 / 9 全红）

全部 9 个存量文件都需重排。差异形态三类（零语义）：① 模块 docstring 与 import 间缺空行；② 长行括号换行；③ 行尾注释对齐空格。

**处置定稿（§5.2）：全量 `ruff format` 落盘，不设存量豁免**——验收方式是产物对比（重排前后同参跑一次，输出一致）。

### S — 安全族（3 条，§5.3 新增）

| 位置 | 码 | 现象 | 判定 |
|:--|:--|:--|:--|
| `db/l3_verify.py:28` | S112 | `try` / `except` / `continue` 未记录异常 | 与同行 BLE001 同处，一并收窄 |
| `pet/convert_pet.py:179` | S324 | `hashlib.md5` | **非安全用途**（产物哈希）——加 `# noqa: S324` 带说明，或换 `sha256` |
| `pet/verify_frontend.py:43` | S324 | `hashlib.md5` | 同上（文件比对哈希） |

`py/pytools_service.py` 的 `subprocess.run`（S603）已用点级 `# noqa: S603` 标注设计内受控调用——工具自身 S 族 0 命中。

---

## 四、A445 改造优先级

| 优先 | 规则 | 缺口 | 理由 |
|:--:|:--|--:|:--|
| **P0** | R1 真缺陷（6 条） | 6 | 真 bug：赋值类型错 / 属性不存在 / 可空值直取属性；改完 `py-type` 才能接进日常 |
| **P0** | R10 全量格式 | 9 文件 | 一次性重排 + 产物对比；先做可让后续 diff 干净（业界标准做法） |
| P1 | R9 + R7 | 33 | `ruff check --fix` 覆盖大部分，剩余人工确认 |
| P1 | R8 + S 族 | 6 | 收窄捕获面 + md5 换 sha256（行为语义要人判） |
| P2 | R1 补注（var-annotated 5） | 5 | 机械补注 |
| P2 | R5 docstring | 39 | 提示档，随改造顺手补 |
| — | R2 / R3 / R4 | — | 已退役，不改造 |

**环境性 2 条（scipy stubs）** 不列入改造——在 mypy overrides 里按模块忽略，或装 `scipy-stubs`，开工时二选一。

---

## 五、已定口径（2026-12-12 莎裁，不再列选项）

| # | 项 | 结论 |
|:--:|:--|:--|
| 1 | R10 是否设存量豁免 | **不设**——一次性全量 `ruff format` + 产物对比验证 |
| 2 | R1 档位 | **倒置严格度**——全局 `check_untyped_defs`，公开面逐模块 `disallow_untyped_defs`；不追 `no-untyped-call` |
| 3 | R2 / R3 / R4 | **退役**——无稳定生态检查器，实测候选全噪音；自研 ast 规则不做 |
| 4 | `py-docstring` 去留 | **保留为提示档**（生态只查「有没有」，查不了「段齐不齐」） |
| 5 | `pystd/scan.py` 去留 | **删**（已软删）——聚合价值已被原生命令覆盖 |
| 6 | bandit | **不单独安装**——用 ruff `S` 族覆盖 SAST 面 |
| 7 | pip-audit / gitleaks | **落「依赖与密钥自检面」**（§5.5），归开发期按需命令，不做成 `py-*` 工具、不设常驻门禁 |

---

## 六、A445 执行后残余（2026-12-12 复核）

| 项 | 状态 |
|:--|:--|
| R6 命名 · R7 导入 · R8 盲异常 · R9 现代语法 · R10 格式 · S 安全族 | **0**——`py-lint mau:tools` 全绿；`ruff format --check` 0；`py-check` 0 错 |
| R1 类型 | **0**——`mypy --config-file mypy.ini .` = `Success: no issues found in 8 source files`（scipy 已按模块豁免，代码缺陷与合并噪音均为 0） |
| R5 docstring | **38 条**段级缺口（提示档，不判红；随 A446 规范定处置） |

**退役（2026-12-12 莎裁）：** `db/l3_verify.py` 已删——一次性 L3 入库逐字核验（A276 时 105/105 通过），库对象现仅剩 1 条、`LIB`/`SRC` 指向他机，使命已完成。空目录 `mau:tools/db/` 一并删除。扫描面由 9 文件变为 **8 文件**。

**配置面（新）：** `mau:tools/mypy.ini`——倒置严格度 + `scipy` 模块豁免 + 公开面 `disallow_untyped_defs`；判定命令由长参数串改为 `mypy --config-file mypy.ini .`（单一配置源）。🔴 该文件必须纯 ASCII（mypy 经 configparser 按 locale 读，中文注释在 GBK 下崩）。

**新版判据命令**

```
cd <mau 仓库根>/tools
python -m mypy --config-file mypy.ini .          # R1
ruff check --select E,W,F,I,N,UP,B,SIM,C4,RUF,PERF,BLE,S --ignore RUF001,RUF002,RUF003,E501,S101 --target-version py312 .   # R6-R9 + S
ruff format --check .                            # R10
py-docstring mau:tools                           # R5（提示档）
```

