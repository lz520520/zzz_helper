# 本地模型验收

在仓库根目录用 PowerShell 运行。需要项目使用的 Go、Node.js、Python 3.11 或更高版本及 PyYAML。本轮冻结的本地数据目录是 `.cache/model-audit-20261205`。它包含库存副本 `inventory.json`、绳网情报站分页和范围清单 `wiki/`、公开游戏数表及版本索引 `public/`。

```powershell
$auditDir = '.cache/model-audit-20261205'
$env:CGO_ENABLED = '0'
go run ./cmd/prepare-ocr
npm --prefix frontend run build
go test ./...
go build -o "$auditDir/zzz-audited.exe" .
python -X utf8 test/model_audit/verify.py --directory $auditDir --app "$auditDir/zzz-audited.exe" --output "$auditDir/final" --resume
```

模型审查脚本使用 Python 和 PyYAML。验证器将单个 EXE 复制到独立目录，以空数据库和空配置启动。先从 MCP 读取内置规则，再由后续各阶段在独立的临时账号中导入库存副本。所有请求均发送到回环地址。每个阶段通过后保存回执，程序、规则、来源、快照或验收脚本发生变化时会重新核验。单文件发布验收可单独执行 `pwsh -File test/model_audit/release_smoke.ps1 -Executable out/zzz_helper-windows-amd64.exe`。

部署后用 `node test/model_audit/analysis_preview.cjs http://127.0.0.1:34119` 在实际访问的端口验证配装分析。脚本使用 Playwright，从菲欧妮详情进入页面，读取并调整技能等级、勾选四件和两件套、改变敌人等级，并检查面板内错误。可通过第二个参数指定已导入且记录了五项技能的代理人。`PLAYWRIGHT_MODULE` 和 `CHROME_PATH` 可分别指向已有的 Playwright 模块与 Chrome。

用 `node test/model_audit/history_replay.cjs http://127.0.0.1:34119 <报告ID>` 验证「继续测试」。选择一条在当前测试库存中可复现、填写了本段能量且有可换单盘的六盘搜索记录。脚本从详情恢复配队和筛选，重复搜索，再修改能量和候选盘做单盘评估。原配队有两位队友时，还会验证只保留第二位的情况。两次计算各保存一条新记录，脚本最后从列表重新打开并核对原报告。

## 查看结果

对能持续数秒的库存搜索记录，运行 `node test/model_audit/search_progress.cjs http://127.0.0.1:34119 <报告ID>`。浏览器先在进度条推进后取消，再搜索到完成，对照已评估数、推荐六盘和最终得分。完成的那次搜索会保存一条新记录。

Web 顶部的「建模状态」展示当前程序加载的通用规则和已知缺口。可按名称、状态和当前账号的等级范围筛选。MCP 的 `model_catalog` 提供同一份项目目录，下列回执记录各项实际跑过的对照。

- `final/coverage.md` 和 `coverage.json` 列出每位代理人、每种套装、每款音擎的验证情况与已知缺口。
- `final/comparisons.md` 并列列出每个四件与两件组合在相同六盘主副词条下的期望，以及满足占用和等级筛选的库存最优期望。库存无法组成六盘时会列出缺失槽位。
- `final/seed.json` 记录席德的双账号、手动覆盖、改变练度、队友、手法与显式零值对照。此次审查前的实际运行记录保存在冻结数据目录的 `seed-before.json`。
- `final/growth.json`、`skills.json` 和 `mindscapes.json` 分别给出成长白值、逐级倍率和影画条件对照。影画 3、5 会调整有效招式等级，训练配置里直接指定的等级优先。已公开的机制和公开资料仍未揭示的效果分别记录。
- `engines.json`、`discs.json`、`equipment_links.json` 记录精炼、佩戴资格、件数及角色循环关联。队伍和异常事件的独立反例见 `supports.json`、`role_mechanics.json`、`reactions.json`。本地库存的实物盘 ID 保存在冻结清单中。

## 计算范围

角色入选时使用快照中的满级条件，规则按本次提供的等级、突破、影画、有效技能等级、音擎、六盘和配队求值。换号测试使用隔离的模拟账号。不同招式的伤害、暴击、忽防及招式限定效果分别结算。参考手法只覆盖说明中的动作和目标状态，覆盖率和触发次数可按手法调整。尚无完整战斗记录的场景应继续标记为估算。

公开数据刷新和代码评审可分别使用同目录的 `catalog_sources.py`、`training_catalog.py` 和 `skill_catalog.py`。离线重跑使用已冻结的数据，业务模型随程序发布。账号的库存、个人覆盖和本机登录存储各自独立。
