# Hyperliquid Trading Agent

基于 AI 的 Hyperliquid 交易所自动交易智能体桌面应用。

由 [Wails3](https://v3.wails.io/) 构建：Go 后端 + React 前端，打包为单个原生桌面程序。

## 功能特性

- **市场扫描器（Scanner）**：按多因子加权评分（新上币、波动率、成交量激增、资金费率极值、市值）筛选候选币种
- **AI 决策**：将市场快照喂给 OpenAI 兼容接口（可自定义 BaseURL / 模型），解析 JSON 格式的开仓 / 平仓 / 观望决策
- **风控管理（Risk Manager）**：仓位大小、最大杠杆、并发仓位数、日 / 周回撤熔断、冷却时间、每日最大交易次数等
- **订单管理**：市价 / 限价下单、止损止盈、平仓、撤单
- **钱包连接**：支持 MetaMask 及 WalletConnect v2（Reown AppKit），通过 EIP-712 签名桥接 Hyperliquid 下单
- **本地持久化**：配置、交易记录、日志均存储在本地 SQLite（`agent.db`），无需外部数据库
- **网络切换**：默认 `testnet`（测试网），可切换主网

## 技术栈

| 层 | 技术 |
|---|---|
| 桌面框架 | Wails v3 (alpha) |
| 后端 | Go 1.25+，`go-hyperliquid`、`go-ethereum`、`modernc.org/sqlite`（纯 Go，无需 CGO） |
| 前端 | React 18 + TypeScript + Vite + Tailwind CSS 4 |
| 钱包 | Reown AppKit + wagmi + viem |
| 图表 | lightweight-charts |

## 项目结构

```
├── main.go                 # 入口：装配数据库、服务、引擎、Wails 应用
├── internal/
│   ├── ai/                 # AI Provider、Prompt 构建、决策解析
│   ├── app/                # Wails 服务层（Go ↔ 前端桥接）
│   ├── config/             # 配置类型与默认值
│   ├── core/               # 交易引擎、行情、账户、风控、订单管理
│   ├── db/                 # SQLite 迁移、配置 / 交易 / 日志读写
│   ├── exchange/           # Hyperliquid 客户端（REST + WebSocket）
│   ├── scanner/            # 多因子市场扫描器
│   └── wallet/             # 钱包会话管理、EIP-712 签名器
├── frontend/               # React 前端（dashboard / scanner / orders / config / logs / wallet）
├── build/                  # 各平台打包配置（Windows / macOS / Linux / iOS / Android）
├── Taskfile.yml            # Task 任务定义（wails3 内部调用）
└── agent.db                # 运行时生成的 SQLite 数据库（首次启动自动创建）
```

---

## 在新设备上从零启动

### 1. 安装依赖环境

| 依赖 | 版本要求 | 安装方式 |
|---|---|---|
| **Go** | ≥ 1.25 | https://go.dev/dl/ |
| **Node.js**（含 npm） | ≥ 20（建议 LTS） | https://nodejs.org/ |
| **Wails3 CLI** | v3 alpha | 见下方命令 |
| **Git** | 任意较新版本 | https://git-scm.com/ |

安装 Wails3 CLI：

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@latest
```

> 确保 `$GOPATH/bin`（Windows 默认 `%USERPROFILE%\go\bin`）已加入 `PATH`，否则找不到 `wails3` 命令。

**各平台额外要求：**

- **Windows**：需要 WebView2 运行时（Windows 11 已内置；Windows 10 缺失时打包器会自动安装）
- **macOS**：需要 Xcode Command Line Tools（`xcode-select --install`）
- **Linux**：需要 `webkit2gtk`、`gtk3` 等开发包，参考 [Wails3 Linux 依赖文档](https://v3.wails.io/getting-started/installation/)

检查环境是否就绪：

```bash
wails3 doctor
```

### 2. 克隆代码并安装前端依赖

```bash
git clone <你的仓库地址> hyperliquid-agent
cd hyperliquid-agent

# 安装前端依赖
cd frontend
npm install
cd ..
```

Go 依赖无需手动安装，首次构建时会自动 `go mod download`（国内网络可先设置代理：`go env -w GOPROXY=https://goproxy.cn,direct`）。

### 3. 配置 WalletConnect（可选但推荐）

如需通过 WalletConnect 扫码连接钱包（MetaMask 浏览器插件直连则可跳过）：

1. 到 https://cloud.reown.com 注册并创建项目，获取 `projectId`
2. 创建 `frontend/.env` 文件：

```env
VITE_WALLETCONNECT_PROJECT_ID=你的项目ID
```

### 4. 启动

**开发模式**（前后端热重载）：

```bash
wails3 dev
```

**生产构建**：

```bash
wails3 build
```

生成的可执行文件在 `bin/` 目录下（Windows 为 `bin/hyperliquid-agent.exe`），双击或命令行运行即可。

**打包为安装包**（NSIS / dmg / AppImage 等）：

```bash
wails3 package
```

### 5. 首次运行配置

应用首次启动会在**当前工作目录**自动创建 `agent.db` 并写入默认配置（默认连接 **testnet 测试网**）。之后在应用界面里完成：

1. **配置 AI**（Config 页面）：填入 OpenAI 兼容接口的 API Key，可自定义 BaseURL 和模型（默认 `https://api.openai.com/v1` + `gpt-4o`）
2. **连接钱包**（Wallet 页面）：MetaMask 直连或 WalletConnect 扫码，签名授权后即可交易
3. **调整风控参数**（Config 页面）：仓位大小、杠杆、止损止盈、回撤熔断等，默认值偏保守
4. **调整扫描器**（Scanner 页面）：因子权重、扫描间隔、币种白名单 / 黑名单
5. 确认无误后在 Dashboard 启动交易引擎

> ⚠️ **务必先在测试网（testnet）验证完整流程后再切换主网。** 本项目涉及真实资金交易，AI 决策存在不确定性，请自行承担风险。

### 从旧设备迁移数据（可选）

配置、交易记录和钱包会话全部存在 `agent.db` 单文件中。把旧设备可执行文件同目录下的 `agent.db` 拷贝到新设备的运行目录即可无缝迁移（API Key、风控参数等都会保留）。

---

## 常见问题

- **`wails3: command not found`**：Go bin 目录未加入 PATH，见上文第 1 步
- **前端报 "WalletConnect 未初始化"**：未设置 `VITE_WALLETCONNECT_PROJECT_ID`，见第 3 步；或直接使用 MetaMask 插件连接
- **启动后行情为空**：钱包未连接时部分账户查询不可用；另请检查本机能否访问 Hyperliquid API
- **修改配置不生效**：配置持久化在 `agent.db`，代码里 `internal/config/defaults.go` 的默认值只在首次建库时写入；删除 `agent.db` 可重置全部配置（会丢失交易记录）

## 免责声明

本软件仅供学习与研究。加密货币合约交易风险极高，使用本软件产生的任何盈亏由使用者自行承担。
