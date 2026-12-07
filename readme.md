# 绝区零驱动盘研究室

在游戏主机上运行 Go 服务。浏览器和 MCP 客户端共用一份 SQLite 库存、截图、配装计算和结果历史。Windows 支持游戏窗口采集。其他系统可以上传截图、同步国服战绩及运行模拟。

## 下载 Windows 版

1. 在 [GitHub Releases](https://github.com/lz520520/zzz_helper/releases) 下载单文件版 `zzz_helper-windows-amd64.exe`，放进可写目录。可用 `Get-FileHash .\zzz_helper-windows-amd64.exe -Algorithm SHA256` 对照同一 Release 的 `SHA256SUMS.txt`。
2. 双击 EXE，或在该目录的 PowerShell 运行 `.\zzz_helper-windows-amd64.exe`。控制台会显示服务地址。
3. 打开[本机研究室](http://127.0.0.1:34119/)。可以直接上传第一张驱动盘截图，或进入「米游社账号」导入战绩。默认库存位于工作目录的 `db/cache.db`。更新程序时先关闭旧服务，再从同一目录运行新 EXE。

Windows x64 成品内置网页、建模数据、SQLite、PP-OCRv6 small 检测与识别模型、ONNX Runtime CPU 推理库及其运行库。首次识别时会在 `%LOCALAPPDATA%\zzz_helper\ocr` 下创建按版本隔离的缓存，断网也能识别本地截图。运行程序无需安装 Python、Node.js、Go 或单独配置 OCR。Go 主程序以 `CGO_ENABLED=0` 构建，通过原生接口调用随包的 ONNX Runtime。

## 从源码构建

在仓库根目录的 PowerShell 中执行以下命令。需要 Go 1.25 或更高版本及 Node.js 22.12 或更高版本。构建 Windows 包时，资源准备工具会从 Visual Studio 的 C++ 工具集查找目标架构的可再发行 DLL。使用自定义目录时可向 `prepare-ocr` 传入 `-crt <Microsoft.VC*.CRT目录>`。[Microsoft 可再发行文件说明](https://learn.microsoft.com/en-us/cpp/windows/redistributing-visual-cpp-files)

```powershell
$env:CGO_ENABLED = '0'
npm --prefix frontend ci
npm --prefix frontend run build
go run ./cmd/prepare-ocr
go test ./...
go build -trimpath -ldflags="-s -w" -o out/zzz_helper-windows-amd64.exe .
.\out\zzz_helper-windows-amd64.exe
```

资源准备工具从固定版本的上游发行包读取模型与推理库并校验 SHA-256。构建工具安装了 Make 时也可以运行 `make build`，Windows 默认生成 `out/zzz_helper.exe`。开发时可执行 `go run .`，并按需运行 `npm --prefix frontend run dev`。可通过 `-db` 和 `-conf` 指向已有库存和配置，`-web` 可指定开发网页目录。Web 接口有不兼容改动时，一并更新 `res/web_api_version.txt`。

### 自动发布

推送到 `master` 或向它提交拉取请求时，GitHub Actions 会在 Windows x64 上运行 Go 测试，构建单个 EXE，并在空目录用成品验证网页、SQLite、回环监听与截图 OCR。可以在该次运行的 Artifacts 下载成品。[CI 工作流](https://github.com/lz520520/zzz_helper/actions/workflows/ci.yml)

发布时给目标提交推送一个新的 `v主版本.次版本.修订号` 标签。以下以 `v0.0.2` 为例。该标签通过测试后，GitHub Release 会附上同一份 EXE 和 SHA-256 校验文件。

```sh
git tag -a v0.0.2 -m "v0.0.2"
git push origin refs/tags/v0.0.2
```

## 用自己的库存计算

1. 打开「米游社账号」用米游社 App 扫码。「更新用户资料」读取昵称、通行证和绑定角色。「刷新战绩」手动同步全部代理人、面板、技能、音擎和已装备的驱动盘，多个 UID 时选择对应角色。「添加账号」创建独立库存，网页和 MCP 共用当前选择。登录和设备标识随档案加密保存，退出登录会保留库存。背包中的散盘可以通过截图补充。[战绩数据模型](https://seria.is-a.dev/genshin.py/reference/clients/chronicle/zzz/)
2. 在游戏内打开代理人的驱动盘替换列表，选好槽位与套装。在「截图采集」选择相同的目标套装、最低等级及起止序号，可勾选自动翻页。程序核对选中框后裁取盘面，使用 PP-OCRv6_small 对照主副词条、百分号和强化次数。疑似有误的结果进入复核队列。也可以上传、粘贴截图或打开连续采集。Windows Graphics Capture 按游戏窗口句柄取图，桌面遮挡时仍可读取。前台输入会聚焦游戏，游戏以管理员身份运行时，采集程序也需要同等权限。
3. 在「驱动盘库」按槽位、套装、稀有度、等级、主副属性和佩戴者组合筛选。点击盘面查看词条和当前佩戴者的二件套、四件套激活情况。「管理这张驱动盘」可调整佩戴关系或修正数据。属性相同的实物副本可分别保存，佩戴者待确认的盘会单独标记。
4. 在「配装分析」按名字查找已导入的代理人和队友，按套装、槽位或实例 ID 搜索候选盘。评估显示换单盘与每档标准副词条的提升。搜索可保持当前各套件数，并允许两套盘交换槽位。默认仅采用该代理人的装备和确认空闲的盘。队友默认跟随战绩练度，也可单独模拟 60 级、核心 F 与当前影画下的满级招式。两种练度都用本次选择的六盘、音擎和局外补充计算队友面板。知更鸟的守护咏叹显示本次初始生命及生效档数，重音节拍和音擎触发条件可分别调整。
5. 在「配装分析 → 招式伤害占比」或「代理人 → 技能与循环」查看和调整占比。同一代理人、同一战斗场景优先使用人工设置，其次使用 Agent 已保存的估算，最后使用随程序发布的角色预设。各招式的基础伤害占比合计 100%。可以撤销本场景的人工设置。计算历史保留当时采用的占比、依据和面板。

米游社返回 `10035` 时，打开「米游社账号 → 开始本人验证」。验证成功会从中断的代理人继续，完整取得角色后再更新库存。官方页面在内存中保存战绩通行凭据，服务按当前账号、设备、登录版本及游戏角色在内存中复用。服务重启后恢复已保存的登录，再次要求本人验证时以米游社响应为准。一次性答题结果仅提交一次。返回 `10041` 表示官方限制访问，可在账号页查看提示。[官方战绩客户端](https://act.mihoyo.com/app/mihoyo-zzz-game-record/m_675807f9.js)

### 如何解读收益

相对提升为 `(新期望 / 当前期望 - 1) × 100%`。例如四件套对普攻增伤 20%，普攻基础伤害占比 60%，该效果向通用增伤区贡献 0.12。已有同区增伤时，最终提高的百分比会低于 12%。场景和角色都没有占比时只计通用效果。锋御锐化伤害按防御力与锐暴伤害结算，暴击率超过 100% 的部分参与第二次判定，直至 200%。挽昼会将初始暴伤的 35% 计入初始暴击率。模拟结果为指定增益覆盖下的单位倍率期望，实战循环与触发时长会影响每秒输出。

默认按 60 级等级基数、单位技能倍率计算直伤、异常或贯穿期望。星见雅的目录预设为霜月直伤，界面也可切换到异常伤害。仓库内置的角色、音擎和套装目录覆盖有限，未配置的套装会显示提示。同步角色会用战绩白值、最终面板和当时穿戴的盘还原计算基线。没有战绩也可以手动填写裸装基础属性。贯穿力目前内置仪玄的转换公式。击破、回能、实际招式频次、异常积蓄周期以及触发覆盖率需要单独建模。

关于更换辅助对招式占比和套装覆盖率的影响，见待评估的[双人联动与三人队手法建模分析](docs/team-rotation-modeling.md)。

## MCP 与协作

本机客户端连接 `http://127.0.0.1:34119/mcp`，传输方式为 Streamable HTTP。网页和 MCP 默认免令牌，仅接受游戏主机自身的连接。要让另一台电脑也能直接访问，在游戏主机启动时填入那台电脑的 IP。可重复使用 `-allow-client` 指定多台电脑。

```powershell
.\zzz_helper-windows-amd64.exe -listen 192.168.1.10:34119 -allow-client 192.168.1.20
```

示例中的 `192.168.1.10` 是游戏主机上要监听的网卡，`192.168.1.20` 是获准访问的客户端。默认只监听 `127.0.0.1`，程序拒绝 `0.0.0.0`、`[::]` 和省略主机名的监听地址。浏览器打开 `http://<游戏主机IP>:34119/`，MCP 客户端连接同一地址下的 `/mcp`。获准的设备可以读写库存、采集截图和操作游戏窗口。若选用令牌认证，在启动服务前设置 `ZZZ_MCP_TOKEN`，网页会提示输入令牌，MCP 客户端通过 `Authorization: Bearer <令牌>` 发送。跨公网部署时使用 HTTPS 反向代理。服务使用 [官方 MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk)。

| 工作 | 工具 |
| --- | --- |
| 读取库存、角色、无盘基线、复核队列、结果摘要 | `workspace`、`agent_read`、`agent_basis`、`disc_list`、`disc_page` |
| 游戏识别、原图与窗口导航 | `game_detect`、`game_capture`、`game_action`、`image_read` |
| 识别、限定套装、跨页采集与复核 | `disc_scan`、`disc_scan_range`、`review_read`、`watch_set` |
| 保存、执行自动配装方案及读取进度 | `plan_save`、`plan_start`、`plan_status` |
| 代理人及佩戴关系 | `agent_save`、`disc_save`、`disc_equip`、`disc_delete` |
| 本机账号档案、登录与资料 | `profile_list`、`profile_add`、`profile_switch`、`login_start`、`login_poll`、`login_forget`、`account_profile` |
| 国服战绩同步与实时进度 | `roster_sync`、`roster_status` |
| 招式、套装、评估与历史 | `weights_save`、`weights_reset`、`catalog`、`set_rule_save`、`evaluate`、`optimize`、`history_read` |

同名 Web 操作接受 `POST /api/op/<工具名>`，参数为 JSON。比如让 Agent「读取星见雅的当前配装，以本场循环估算各类招式占比并说明依据，保持其他代理人的装备，比较新出的 5 号盘」。网页定时刷新共享库存与结果。依赖截图进行推理的模型可以直接读取 MCP 图片内容。

## 数据与验证

### 重复执行配装方案

在「配装分析」选择代理人、队友练度、套装、最低等级和可替换槽位，再保存为命名方案。未开放的槽位沿用身上的盘。以挽昼为例，勾选“保持当前套装与件数”、最低等级 15、知更鸟“毕业模拟”，可分别保存最高期望和要求局内满暴的方案。每次计算都会重新读取当前装备、队友音擎阶数和四件套。报告列出每槽符合条件的实物数、剪枝后的候选数和实际评估的组合数。锋御的满暴约束取局内 200%，局外目标随武器、被动与套装变化。

“保存并用现有库存计算”直接搜索。“保存并自动采集、计算”可从 Windows 游戏主菜单、代理人装备页或驱动盘替换页开始。程序核对已绑定角色 UID，重置游戏筛选并勾选目标套装，逐槽翻页。程序从缩略卡读取等级，只打开已确认的 15 级盘。模糊标签会放大重读，仍无法确认时会给出槽位和序号。截图、库存与报告都留在该账号档案内。采集模式的搜索候选限于本轮实际观察到的实物。页面可在运行中关闭，重新选择同一方案即可查看进度。遇到无法确定的词条时，在「截图采集」核对原图，回到方案选择“复核后继续计算”。

库存为每张盘分配独立实例 ID。战绩更新先保留同一佩戴者仍在用的盘，再匹配本批次换手、曾装备或已收录的空闲盘。离开战绩视野的盘暂记佩戴状态待确认，后续空闲截图可解除该状态。同一次遍历的两个独立格子至少代表两张实物，同词条、同等级也分别保存。显示信息完全相同时，只能确认数量和已知佩戴关系，无法还原两张实物互换的先后。模拟中可以合并等效候选，库存实物数量保持独立。

代理人档案按槽位展示主副词条。S 级盘的强化次数按标准单次副词条数值折算。首次查看的官方角色立绘、音擎和驱动盘图片会缓存在本机。技能与循环页保留每个招式的标题、操作和效果，按场景展示已保存的伤害占比。

「无盘基线」与六盘搜索使用同一份局外面板。战绩首次取得时记录当时穿戴的盘，推算时扣掉这些盘的固定词条、白值乘以百分比词条的部分及已建模的局外套装效果，再为每个候选组合重新计算。零盘战绩可直接提供实测面板。战绩显示值有取整，未建模的套装条件会影响估算。

默认数据库为 `db/cache.db`。在旧安装目录启动或指定原库路径时，首次启动会在一个事务内导入旧版 `driver_cache` 与 `driver_fuzz`，同时关联可找到的旧截图。旧盘缺少佩戴记录，迁移后可以同步或在库存确认空闲。原表保留。可在 `conf` 下放置 `agents.yml`、`engines.yml`、`driver.yml` 覆盖对应的内置目录。每份数据库绑定一个已同步 UID。

Windows 使用当前用户的 DPAPI 保护登录数据。Linux 和 macOS 使用 AES-GCM，密钥保存在当前用户配置目录下的 `zzz-drive-lab/miyoushe.key`，仅该系统用户可读写。登录二维码和本人验证结果只在本次操作中使用。[Windows DPAPI](https://learn.microsoft.com/en-us/windows/win32/api/dpapi/nf-dpapi-cryptprotectdata)

如需在成品上复验，先按上文构建 EXE，再运行 `pwsh -File test/model_audit/release_smoke.ps1 -Executable out/zzz_helper-windows-amd64.exe`。测试会在临时目录验证从启动、截图入库到重启读取的完整过程。离线模型研究脚本的单独依赖见[本地模型验收](test/model_audit/README.md)。独立的米游社签到命令可用 `go run ./cmd/sign` 启动，沿用 `conf/config.yml` 的配置。
