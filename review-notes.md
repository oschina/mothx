# Review Notes — v1.3.108 发布审查

- 审查日期：2026-12-01
- 审查范围：`18d5a609`（v1.3.108）相对 `v1.3.108-pre-5` 的发布增量，实质代码为 Linux 无边框/CSD 修复（`fdb1b2fd`），工作区当前为两轮修复后的未提交状态
- 结论：审查发现 6 项问题，其中 5 项已修复并通过测试，第 6 项（弃用产品版本号）按策略不 bump，已写入发布流程；另有一项后续重构建议

## 问题清单

| # | 问题 | 严重度 | 状态 | 位置 |
|---|------|--------|------|------|
| 1 | 无边框窗口最外 5px 为应用内缩放热区，压住标题栏控件，点关闭/最小化会变成缩放 | 中（体验回退） | 已修复 | `native/internal/desktop/view_chrome.go`、`run.go` |
| 2 | 进程冒烟测试依赖本机 provider 凭据，干净机器上 `make native-test` 必红 | 中（测试卫生） | 已修复 | `native/internal/desktop/runtime_process_test.go` |
| 3 | Linux 无边框/CSD 修复没有 changelog 条目 | 低（发布卫生） | 已修复 | `docs/en/changelog.md`、`docs/zh/changelog.md` |
| 4 | `changelog_online_*` 头部仍是 v1.3.109，与已发布版本不一致 | 低（发布卫生） | 已修复 | `docs/changelog_online_en.md`、`docs/changelog_online_zh.md` |
| 5 | ACP 无条件广告 `manageCron`，但无 provider 时 `cron/list` 返回 -32000 | 中（产品行为） | 已修复（第一阶段） | `internal/acp/manage.go`、`native/internal/feature/cron/` |
| 6 | `desktop/package.json` 停在 `1.3.108-pre-1` | 低（弃用产品） | 按策略不 bump，已写入发布流程 | `desktop/package.json`、`docs/*/development.md` |

## 已修复项说明

1. **标题栏内缩**：新增 `nativeResizeInset = 5`（对应 MyGo `resizeInset`）与 `nativeTitleBarBorder = 1`。Linux 下标题栏加 5px 上/右内缩、高度加 5px，控件保持 40px；实测关闭按钮位于 `x 1129–1175, y 5–45`，Windows 路径保持贴边不变。新增 `TestLinuxTitleBarClearsResizeStrip` 防回归。
2. **测试凭据**：冒烟测试改为 `t.Setenv("DEEPSEEK_API_KEY", "sk-test")`，隔离 `MOTHX_DIR` 下也能确定性通过，不再依赖本机环境。
3. **Changelog**：v1.3.108「Bug Fixes / 问题修复」补上 Linux 窗口条目（中英文）。
4. **Online changelog**：归位为 v1.3.108 单版本；v1.3.109 段落仍保留在 `changelog.md`，无内容丢失。
5. **Cron 面板空态（第一阶段）**：`handleManageCronList` 在调度器前置条件不满足时不再返回 RPC error，改为 `{enabled: false, ready: false, reason: "cron_unavailable", jobs: []}`；成功响应带 `ready: true`。Native `ListView` 增加 `Ready/Reason`，未就绪时面板显示空列表与「定时任务未就绪」提示横幅，而非错误卡。新增 `TestManageCronListDegradesWithoutProvider`（ACP 侧）与 `TestCronPanelShowsNotReadyStateWithoutProvider`（Native 侧）。
6. **Desktop 版本策略**：普通发布不 bump 弃用产品的 `desktop/package.json`，避免暗示发布了未经验证的包；已在中英文 `development.md` 的 Release Process 增加「Desktop（已弃用）」小节：手工构建时先 bump，完整一个发布周期无 Desktop 资产后删除 `desktop/`。

## 后续重构建议（未实施）

第二阶段：把 cron 的 SQLite store 与 scheduler/AgentManager 拆开——list/CRUD 只依赖 `settings.GetSessionDir()`，调度器在任务真正执行时懒加载。这样用户可以先建任务、后配 provider。当前第一阶段已消除用户可见的报错，该重构可单独排期。

## 验证证据

- `make native-test`：全部包 ok（`internal/desktop` 实跑，非缓存）
- `make native-vet`：`go vet ./...` 与 `go tool mygo vet .` 通过
- `make native-build`：`native/build/mothx-native` 构建通过
- `gofmt -l`：无输出
