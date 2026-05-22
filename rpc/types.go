package types

import "math/big"

type ChainID int

const (
	Ethereum ChainID = 1
	Solana   ChainID = 2
	Arbitrum ChainID = 3
	Polygon  ChainID = 4
)

type DEX string

const (
	UniswapV2 DEX = "UniswapV2"
	UniswapV3 DEX = "UniswapV3"
	Raydium   DEX = "Raydium"
	Orca      DEX = "Orca"
	SushiSwap DEX = "SushiSwap"
)

type PoolData struct {
	Chain        ChainID
	ChainName    string
	DEX          DEX
	PoolAddress  string
	TokenA       string
	TokenB       string
	TokenASymbol string
	TokenBSymbol string
	Liquidity    *big.Float
	APR          float64
	Slippage     float64
	Volume24h    *big.Float
	Fee24h       *big.Float
	LastUpdated  int64
}

type StrategyResult struct {
	Pool           PoolData
	Score          float64
	RiskLevel      string
	MEVProbability float64
	Recommendation string
}

func (c ChainID) String() string {
	switch c {
	case Ethereum:
		return "Ethereum"
	case Solana:
		return "Solana"
	case Arbitrum:
		return "Arbitrum"
	case Polygon:
		return "Polygon"
	default:
		return "Unknown"
	}
}
