# Hyperliquid Trading Agent

**A multi-agent workspace for exploring and executing Hyperliquid trading workflows.**

[![License: Apache-2.0](https://img.shields.io/badge/License-Apache--2.0-blue.svg)](LICENSE) ![Go](https://img.shields.io/badge/Go-1.25%2B-00ADD8?logo=go&logoColor=white) ![React](https://img.shields.io/badge/React-18-61DAFB?logo=react&logoColor=black)

**English** | [简体中文](#chinese)

Bring market context, specialist votes, risk controls and order management together in a Go + React desktop app. Run it as a native Wails app, or use the headless HTTP server and Docker tasks.

[Features](#features) · [Quick start](#quick-start) · [First-run setup](#first-run-setup) · [Server and Docker](#server-and-docker) · [Tech stack](#tech-stack) · [中文](#chinese)

**Start on testnet.** Trading involves risk, and AI decisions can be wrong. This project is not financial advice and does not guarantee returns. Review configuration and risk limits, protect wallet keys, and validate the workflow before using real funds.

## How it works

![Hyperliquid Trading Agent architecture](architecture.png)

`Scanner + data feeds → five specialist votes → veto / consensus gate → chief decision → orders and decision ledger`

Technical, derivatives, sentiment, on-chain and risk agents vote in parallel; a chief agent makes the final decision. The ledger records votes, veto reasons, the chief decision and execution results so the workflow can be inspected.

## Features

**Market discovery.** Rank candidates using factors such as new listings, volatility, volume surges, extreme funding rates and market cap.

**Context.** Bring Fear & Greed, CryptoPanic news, and DeFiLlama TVL and stablecoin data into agent context.

**Configurable AI.** Use an OpenAI-compatible API with a custom base URL and models; main and lightweight models can be configured separately.

**Risk controls.** Configure position size, leverage, concurrent positions, daily/weekly drawdown circuit breakers, cooldown and daily trade limits.

**Trading and wallets.** Market and limit orders, stop-loss/take-profit, close and cancel; MetaMask and WalletConnect v2 via Reown AppKit with EIP-712 signing.

**Local state.** Configuration, trades, wallet sessions and logs are stored in SQLite (`agent.db`), without an external database. Testnet is the default; mainnet can be selected.

## Quick start

### Prerequisites

Install [Git](https://git-scm.com/downloads), [Go 1.25+](https://go.dev/dl/) and [Node.js 20+](https://nodejs.org/) with npm. Install the Wails v3 CLI and check platform dependencies:

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@latest
wails3 doctor
```

Ensure the Go bin directory is on your PATH. Windows needs WebView2; macOS needs Xcode Command Line Tools; Linux needs WebKitGTK and GTK3. See the [Wails documentation](https://v3.wails.io/) for platform requirements.

### Clone and run

```sh
git clone https://github.com/Alby1228/hyperliquid-agent.git
cd hyperliquid-agent
cd frontend && npm install && cd ..
go mod tidy
wails3 dev
```

For a production build, run `wails3 build`; the executable is placed in `bin/`. To create an installer (such as NSIS, dmg or AppImage), run `wails3 package`.

For WalletConnect QR-code connections, create a project at [Reown Cloud](https://cloud.reown.com/) and add `VITE_WALLETCONNECT_PROJECT_ID=your_project_id` to `frontend/.env`. This is optional for a direct MetaMask browser-extension connection.

## First-run setup

On first launch the app creates `agent.db` in the working directory and writes default settings, including the testnet network. In the app:

**AI Config:** enter an OpenAI-compatible API key and configure the base URL, main model and lightweight model as needed.

**Wallet:** connect MetaMask or WalletConnect and authorize signing. Treat wallet access and local data as sensitive.

**Risk Config:** review position size, leverage, stop-loss/take-profit and drawdown limits. Adjust scanner factors, interval and allow/deny lists, and agent decision weights before starting the engine from the Dashboard.

Validate the full flow on testnet first. The SQLite file also holds configuration, trade records, wallet sessions and agent ledgers; protect it and back it up carefully when moving devices.

## Server and Docker

For a headless HTTP API, use the repository's Taskfile (requires the Task CLI):

```sh
task run:server
task build:server
```

The production server binary is built at `bin/hyperliquid-agent-server`. Docker tasks build and run an image; the default run maps port 8080.

```sh
task build:docker
task run:docker
```

To customize the tag and port, use `task build:docker TAG=myagent:v1.0.0` and `task run:docker TAG=myagent:v1.0.0 PORT=9090`.

## Tech stack

**Desktop:** Wails v3 (alpha). **Backend:** Go 1.25+, go-hyperliquid, go-ethereum and modernc.org/sqlite. **Frontend:** React 18, TypeScript, Vite and Tailwind CSS 4. **State and charts:** Zustand, lightweight-charts and Recharts. **Wallet:** Reown AppKit, wagmi and viem.

Explore [`internal/agents/`](internal/agents/) for the agent pipeline, [`frontend/`](frontend/) for the UI, and [`Taskfile.yml`](Taskfile.yml) for build and server tasks.

## Troubleshooting

If `wails3` or `go` is not found, check your PATH and restart the terminal. Run `wails3 doctor` to identify missing platform dependencies. The [Chinese guide](#chinese) below includes platform-by-platform installation steps and more troubleshooting.

## Contributing and license

Issues and pull requests are welcome. If this project helps you explore multi-agent trading, consider giving it a star.

Licensed under the [Apache License 2.0](LICENSE).

---


## Chinese

[English](#hyperliquid-trading-agent) | **简体中文**

基于 AI 多智能体的 Hyperliquid 自动交易桌面应用，将市场信息、智能体投票、风控和订单管理整合在一起。

**请先在测试网验证。** 交易有风险，AI 决策可能出错；本项目不构成投资建议，也不保证收益。使用真实资金前请检查配置与风控参数，并妥善保护钱包和本地数据。

由 [Wails3](https://v3.wails.io/) 构建：Go 后端 + React 前端，打包为单个原生桌面程序。同时支持 **Server 模式**（无 GUI，HTTP API）和 **Docker 部署**。

## 功能特性

- **多智能体决策管线（Multi-Agent Pipeline）**：5 个投票智能体（技术面 / 衍生品 / 情绪 / 链上 / 风控）+ 1 个首席决策智能体，并行投票 → 否决/共识门控 → 首席裁决
- **市场扫描器（Scanner）**：按多因子加权评分（新上币、波动率、成交量激增、资金费率极值、市值）筛选候选币种
- **外部数据源（Data Feeds）**：自动拉取 Fear & Greed 指数、CryptoPanic 新闻、DeFiLlama TVL / 稳定币数据，注入智能体上下文
- **AI 决策**：支持 OpenAI 兼容接口（可自定义 BaseURL / 模型），主模型（技术/衍生品/首席）与轻量模型（情绪/链上）可分别配置
- **风控管理（Risk Manager）**：仓位大小、最大杠杆、并发仓位数、日 / 周回撤熔断、冷却时间、每日最大交易次数
- **订单管理**：市价 / 限价下单、止损止盈、平仓、撤单
- **钱包连接**：支持 MetaMask 及 WalletConnect v2（Reown AppKit），通过 EIP-712 签名桥接 Hyperliquid 下单
- **交易账本（Ledger）**：自动记录每笔交易决策的完整链路（各智能体投票结果、否决原因、首席裁决、执行结果）
- **本地持久化**：配置、交易记录、钱包会话、日志均存储在本地 SQLite（`agent.db`），无需外部数据库
- **网络切换**：默认 `testnet`（测试网），可切换主网

## 技术栈

| 层 | 技术 |
|---|---|
| 桌面框架 | Wails v3 (alpha) |
| 后端 | Go 1.25+，`go-hyperliquid`、`go-ethereum`、`modernc.org/sqlite`（纯 Go，无需 CGO） |
| 前端 | React 18 + TypeScript + Vite + Tailwind CSS 4 |
| 状态管理 | Zustand |
| 图表 | lightweight-charts + Recharts |
| 钱包 | Reown AppKit + wagmi + viem |

## 项目结构

```
├── main.go                 # 入口：装配数据库、服务、智能体、引擎、Wails 应用
├── internal/
│   ├── agents/             # 多智能体：tech/derivatives/sentiment/onchain/risk/chief + Orchestrator
│   ├── ai/                 # AI Provider、Prompt 构建、决策解析
│   ├── app/                # Wails 服务层（Go ↔ 前端桥接）
│   ├── config/             # 配置类型与默认值
│   ├── core/               # 交易引擎、行情、账户、风控、订单管理
│   ├── datafeeds/          # 外部数据源：Fear & Greed / CryptoPanic / DeFiLlama
│   ├── db/                 # SQLite 迁移、配置 / 交易 / 日志读写
│   ├── exchange/           # Hyperliquid 客户端（REST + WebSocket）
│   ├── scanner/            # 多因子市场扫描器
│   └── wallet/             # 钱包会话管理、EIP-712 签名器
├── frontend/               # React 前端
│   └── src/
│       ├── components/
│       │   ├── dashboard/  # 仪表盘（引擎控制、净值曲线）
│       │   ├── scanner/    # 扫描器配置与候选列表
│       │   ├── agents/     # 智能体投票详情（Agent Votes）
│       │   ├── ledger/     # 交易决策账本（Ledger）
│       │   ├── weights/    # 智能体权重调整
│       │   ├── orders/     # 订单管理
│       │   ├── config/     # AI / 风控 / 策略配置
│       │   ├── logs/       # 运行日志查看
│       │   ├── wallet/     # 钱包连接管理
│       │   └── layout/     # 布局组件（Header / Sidebar）
│       ├── hooks/          # 自定义 React Hooks
│       ├── services/       # 前端服务层（WalletConnect 等）
│       ├── store/          # Zustand 全局状态
│       └── types/          # TypeScript 类型定义
├── build/                  # 各平台打包配置（Windows / macOS / Linux / iOS / Android）
├── Taskfile.yml            # Task 任务定义（wails3 内部调用）
└── agent.db                # 运行时生成的 SQLite 数据库（首次启动自动创建）
```

---

## 在一台全新机器上从零运行

以下适用于**刚装好操作系统、什么都没装**的设备。按顺序执行即可。

### 第一步：安装 Git

**Windows**：下载安装 [Git for Windows](https://git-scm.com/download/win)

安装时注意：
- 在 "Adjusting your PATH environment" 步骤，选择 **"Git from the command line and also from 3rd-party software"**（第二个选项）
- 其余选项保持默认即可

安装完成后，打开 **Git Bash**（后续所有命令都在 Git Bash 中执行）。

**macOS**：
```bash
# 方式一：Xcode Command Line Tools 自带
xcode-select --install

# 方式二：Homebrew
brew install git
```

**Linux (Ubuntu/Debian)**：
```bash
sudo apt update && sudo apt install git -y
```

验证安装：
```bash
git --version
# 应输出类似：git version 2.47.0
```

### 第二步：安装 Go

1. 打开 https://go.dev/dl/ ，下载对应平台的安装包

| 平台 | 推荐安装方式 |
|---|---|
| **Windows** | 下载 `.msi` 安装包，双击运行，一路 Next（默认安装到 `C:\Program Files\Go\`） |
| **macOS** | 下载 `.pkg` 安装包；或用 Homebrew：`brew install go` |
| **Linux** | 下载 `.tar.gz`，解压到 `/usr/local`（见下方命令） |

**Linux 手动安装**：
```bash
# 以 go1.25.3 为例（请替换为最新版本）
wget https://go.dev/dl/go1.25.3.linux-amd64.tar.gz
sudo rm -rf /usr/local/go
sudo tar -C /usr/local -xzf go1.25.3.linux-amd64.tar.gz
```

2. **配置环境变量**（Windows `.msi` 安装包会自动配置，可跳过）：

在 `~/.bashrc` 或 `~/.zshrc` 末尾添加：
```bash
export PATH=$PATH:/usr/local/go/bin:$HOME/go/bin
```

然后执行 `source ~/.bashrc`（或重新打开终端）。

3. 验证安装：
```bash
go version
# 应输出：go version go1.25.3 ...
```

### 第三步：安装 Node.js

1. 打开 https://nodejs.org/ ，下载 **LTS 版本**（≥ 20）

| 平台 | 推荐安装方式 |
|---|---|
| **Windows** | 下载 `.msi` 安装包，勾选 "Automatically install the necessary tools" |
| **macOS** | 下载 `.pkg`；或用 Homebrew：`brew install node` |
| **Linux** | 使用 NodeSource 仓库（见下方命令） |

**Linux (Ubuntu/Debian)**：
```bash
curl -fsSL https://deb.nodesource.com/setup_22.x | sudo -E bash -
sudo apt install nodejs -y
```

2. 验证安装：
```bash
node --version   # 应 ≥ v20
npm --version    # 应 ≥ 10
```

### 第四步：安装 Wails3 CLI

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@latest
```

> **Windows 用户**：默认 Go bin 目录为 `%USERPROFILE%\go\bin`。`.msi` 安装包通常已自动将其加入 PATH。如果 `wails3` 命令找不到，手动添加即可：
> 1. 打开 "编辑系统环境变量" → "环境变量"
> 2. 在用户变量 `Path` 中添加 `%USERPROFILE%\go\bin`

验证安装：
```bash
wails3 doctor
```

`wails3 doctor` 会检查所有依赖是否就绪。如果全部显示 ✅，说明环境已配置完成。

**各平台额外依赖**：

| 平台 | 需要 | 说明 |
|---|---|---|
| **Windows** | WebView2 运行时 | Windows 11 已内置；Win 10 缺少时 NSIS 打包器会自动下载安装 |
| **macOS** | Xcode Command Line Tools | `xcode-select --install` |
| **Linux** | webkit2gtk、gtk3 等 | 详见 [Wails3 Linux 依赖](https://v3.wails.io/getting-started/installation/) |

### 第五步：获取源代码

```bash
git clone https://github.com/Alby1228/hyperliquid-agent.git hyperliquid-agent
cd hyperliquid-agent
```

### 第六步：安装依赖并构建

```bash
# 安装前端依赖
cd frontend && npm install && cd ..

# 整理 Go 依赖（国内网络可先切代理，见下方）
go mod tidy
```

> **国内网络加速**（二选一）：
> ```bash
> # Go 代理
> go env -w GOPROXY=https://goproxy.cn,direct
>
> # npm 镜像
> npm config set registry https://registry.npmmirror.com
> ```

### 第七步：配置 WalletConnect（可选但推荐）

如需通过 WalletConnect 扫码连接钱包（MetaMask 浏览器插件直连则可跳过）：

1. 到 https://cloud.reown.com 注册并创建项目，获取 `projectId`
2. 在 `frontend/` 目录下创建 `.env` 文件：

```env
VITE_WALLETCONNECT_PROJECT_ID=你的项目ID
```

### 第八步：启动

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

---

## Server 模式（无 GUI）

如果需要在服务器上运行（无桌面环境），可构建 Server 模式，纯 HTTP API 对外提供服务：

```bash
# 开发服务器（热重载）
task run:server

# 生产构建
task build:server
# 生成 bin/hyperliquid-agent-server
```

### Docker 部署

```bash
# 构建 Docker 镜像
task build:docker

# 运行（映射到 8080 端口）
task run:docker

# 自定义标签和端口
task build:docker TAG=myagent:v1.0.0
task run:docker TAG=myagent:v1.0.0 PORT=9090
```

---

## 首次运行配置

应用首次启动会在**当前工作目录**自动创建 `agent.db` 并写入默认配置（默认连接 **testnet 测试网**）。在应用界面里完成：

1. **配置 AI**（Config → AI Config）：填入 OpenAI 兼容接口的 API Key，可自定义 BaseURL、主模型和轻量模型（默认 `https://api.openai.com/v1` + `gpt-4o`；轻量模型为空则回退到主模型）
2. **连接钱包**（Wallet 页面）：MetaMask 直连或 WalletConnect 扫码，EIP-712 签名授权后即可交易
3. **调整风控参数**（Config → Risk Config）：仓位大小、杠杆、止损止盈、回撤熔断等，默认值偏保守
4. **调整扫描器**（Scanner 页面）：因子权重、扫描间隔、币种白名单 / 黑名单
5. **调整智能体权重**（Weights 页面）：5 个投票智能体各自的决策权重（默认等权重 0.20）
6. 确认无误后在 **Dashboard** 启动交易引擎

> ⚠️ **务必先在测试网（testnet）验证完整流程后再切换主网。** 本项目涉及真实资金交易，AI 决策存在不确定性，请自行承担风险。

### 从旧设备迁移数据（可选）

配置、交易记录、钱包会话、智能体账本全部存在 `agent.db` 单文件中。把旧设备可执行文件同目录下的 `agent.db` 拷贝到新设备的运行目录即可无缝迁移。

---

## 常见问题

- **`wails3: command not found`**：Go bin 目录未加入 PATH，见第四步
- **`go: command not found`**：Go 未安装或 PATH 未配置，见第二步
- **`npm: command not found`**：Node.js 未安装，见第三步
- **前端报 "WalletConnect 未初始化"**：未设置 `VITE_WALLETCONNECT_PROJECT_ID`，见第七步
- **启动后行情为空**：钱包未连接时部分账户查询不可用；另请检查本机能否访问 Hyperliquid API
- **修改配置不生效**：配置持久化在 `agent.db`，代码里 `internal/config/defaults.go` 的默认值只在首次建库时写入；删除 `agent.db` 可重置全部配置（会丢失交易记录、账本数据）
- **智能体投票全部 abstention（弃权）**：检查 AI 连接是否正常（Config 页面可测试连接）；确认 API Key 有效且 BaseURL 可达
- **国内网络 `go mod tidy` 超时**：设置 `go env -w GOPROXY=https://goproxy.cn,direct`

## 免责声明

本软件仅供学习与研究。加密货币合约交易风险极高，使用本软件产生的任何盈亏由使用者自行承担。
