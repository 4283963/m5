# DeFi Multi-Chain Liquidity Pool Yield Scanner

一个专门在终端运行的 DeFi 多链流动性矿池收益扫描命令行工具（CLI）。

## 功能特性

- **多链 RPC 轮询**：并发拉取以太坊、Solana 等链上各个 DEX（Uniswap、Raydium、SushiSwap、Orca）的实时滑点和年化收益数据
- **智能策略计算**：通过算法评估综合收益并计算 MEV（夹子机器人）攻击风险
- **炫酷 TUI 界面**：使用 Bubbletea 库渲染动态表格，高亮收益最高的矿池

## 项目结构

```
m5/
├── main.go                 # 主入口
├── go.mod                  # Go 依赖管理
├── Makefile                # 构建配置
├── rpc/                    # RPC 轮询模块
│   ├── poller.go          # 轮询器 - 并发拉取多链数据
│   ├── ethereum.go        # 以太坊客户端
│   ├── solana.go          # Solana 客户端
│   └── types.go           # 数据类型定义
├── strategy/               # Rust 策略计算模块
│   ├── Cargo.toml         # Rust 配置
│   └── src/
│       └── lib.rs         # 策略计算和 MEV 风险评估
└── tui/                    # TUI 界面模块
    └── model.go           # Bubbletea TUI 实现
```

## 架构说明

### 1. RPC 轮询模块 (Go)

- 并发拉取多条链的数据
- 支持以太坊 (Uniswap V3, SushiSwap)
- 支持 Solana (Raydium, Orca)
- 可配置的轮询间隔（默认15秒）
- 当 RPC 不可用时使用模拟数据

### 2. 策略计算模块 (Rust)

- **收益评分算法**:
  - APR 加权 (2x)
  - 流动性对数评分
  - 交易量比率评分
  - 手续费收益评分
  - 滑点惩罚

- **MEV 风险评估**:
  - 滑点因子 (5x 权重)
  - 交易量/流动性比率
  - DEX 类型因子
  - 综合风险等级: LOW / MEDIUM / HIGH / EXTREME

### 3. TUI 界面 (Go + Bubbletea)

- 动态表格展示矿池数据
- 实时更新（每5秒刷新）
- 颜色编码:
  - 金色: 收益最高
  - 绿色: 良好
  - 黄色: 中等
  - 红色: 高风险
- 键盘导航:
  - `↑/k`: 上移
  - `↓/j`: 下移
  - `g`: 回到顶部
  - `G`: 跳到底部
  - `q`: 退出

## 快速开始

### 前置要求

- Go 1.21+
- Rust 1.70+
- Cargo

### 安装依赖

```bash
make deps
```

### 开发模式运行（使用模拟数据）

```bash
make dev
```

### 完整构建

```bash
make build
```

### 运行

```bash
make run
```

### 配置 RPC 节点

通过环境变量配置自定义 RPC 节点：

```bash
export ETH_RPC_URL="https://your-ethereum-rpc.com"
export SOLANA_RPC_URL="https://your-solana-rpc.com"
make run
```

## 支持的 DEX

| Chain    | DEX        | Status |
|----------|------------|--------|
| Ethereum | Uniswap V3 | ✅     |
| Ethereum | SushiSwap  | ✅     |
| Solana   | Raydium    | ✅     |
| Solana   | Orca       | ✅     |

## 数据字段说明

| 字段       | 说明                          |
|------------|-------------------------------|
| Chain      | 区块链名称                    |
| DEX        | 去中心化交易所                |
| Pool       | 交易对 (TokenA/TokenB)        |
| APR        | 年化收益率                    |
| Slippage   | 滑点百分比                    |
| Liquidity  | 池内总流动性 (USD)            |
| Score      | 综合收益评分 (0-100)          |
| Risk       | MEV 风险等级                  |
| MEV%       | MEV 攻击概率                  |

## License

MIT
