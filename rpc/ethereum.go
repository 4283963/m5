package rpc

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"time"

	"github.com/defi-scanner/m5/rpc/types"
)

type EthereumClient struct {
	rpcClient   *RPCClient
	graphQLURL  string
}

func NewEthereumClient(rpcURL string) (*EthereumClient, error) {
	endpoints := []string{
		"https://eth.llamarpc.com",
		"https://ethereum-rpc.publicnode.com",
		"https://rpc.ankr.com/eth",
	}

	if rpcURL != "" {
		endpoints = append([]string{rpcURL}, endpoints...)
	}

	return &EthereumClient{
		rpcClient:  NewRPCClient(endpoints),
		graphQLURL: "https://api.thegraph.com/subgraphs/name/uniswap/uniswap-v3",
	}, nil
}

func (c *EthereumClient) FetchTopPools(limit int) ([]types.PoolData, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pools, err := c.queryUniswapPools(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query Uniswap pools: %w", err)
	}

	if pools == nil {
		return nil, fmt.Errorf("query returned nil pools")
	}

	return pools, nil
}

func (c *EthereumClient) queryUniswapPools(ctx context.Context, limit int) ([]types.PoolData, error) {
	query := fmt.Sprintf(`{
		pools(first: %d, orderBy: totalValueLockedUSD, orderDirection: desc) {
			id
			token0 {
				symbol
				id
			}
			token1 {
				symbol
				id
			}
			totalValueLockedUSD
			feeTier
			volumeUSD
			feesUSD
		}
	}`, limit)

	result, err := c.rpcClient.CallGraphQL(ctx, c.graphQLURL, query, nil)
	if err != nil {
		return nil, fmt.Errorf("GraphQL call failed: %w", err)
	}

	if result == nil || len(result) == 0 {
		return nil, fmt.Errorf("GraphQL returned empty data")
	}

	var data struct {
		Pools []struct {
			ID                 string `json:"id"`
			Token0             struct {
				Symbol string `json:"symbol"`
				ID     string `json:"id"`
			} `json:"token0"`
			Token1 struct {
				Symbol string `json:"symbol"`
				ID     string `json:"id"`
			} `json:"token1"`
			TotalValueLockedUSD string `json:"totalValueLockedUSD"`
			FeeTier             string `json:"feeTier"`
			VolumeUSD           string `json:"volumeUSD"`
			FeesUSD             string `json:"feesUSD"`
		} `json:"pools"`
	}

	if err := json.Unmarshal(result, &data); err != nil {
		return nil, fmt.Errorf("failed to unmarshal GraphQL response: %w", err)
	}

	if data.Pools == nil || len(data.Pools) == 0 {
		return nil, fmt.Errorf("no pools found in GraphQL response")
	}

	pools := make([]types.PoolData, 0, len(data.Pools))

	for _, p := range data.Pools {
		if p.ID == "" {
			continue
		}

		liquidity, ok := new(big.Float).SetString(p.TotalValueLockedUSD)
		if !ok {
			liquidity = new(big.Float).SetFloat64(0)
		}

		volume, ok := new(big.Float).SetString(p.VolumeUSD)
		if !ok {
			volume = new(big.Float).SetFloat64(0)
		}

		fees, ok := new(big.Float).SetString(p.FeesUSD)
		if !ok {
			fees = new(big.Float).SetFloat64(0)
		}

		apr := calculateAPR(fees, liquidity)
		slippage := estimateSlippage(liquidity)

		pool := types.PoolData{
			Chain:        types.Ethereum,
			ChainName:    "Ethereum",
			DEX:          types.UniswapV3,
			PoolAddress:  p.ID,
			TokenA:       p.Token0.ID,
			TokenB:       p.Token1.ID,
			TokenASymbol: safeString(p.Token0.Symbol, "UNKNOWN"),
			TokenBSymbol: safeString(p.Token1.Symbol, "UNKNOWN"),
			Liquidity:    liquidity,
			APR:          apr,
			Slippage:     slippage,
			Volume24h:    volume,
			Fee24h:       fees,
			LastUpdated:  time.Now().Unix(),
		}

		pools = append(pools, pool)
	}

	if len(pools) == 0 {
		return nil, fmt.Errorf("no valid pools after parsing")
	}

	return pools, nil
}

func calculateAPR(fees, liquidity *big.Float) float64 {
	if fees == nil || liquidity == nil {
		return 0
	}
	feesVal, _ := fees.Float64()
	liqVal, _ := liquidity.Float64()
	if liqVal <= 0 {
		return 0
	}
	return (feesVal / liqVal) * 365 * 100
}

func estimateSlippage(liquidity *big.Float) float64 {
	if liquidity == nil {
		return 0.1
	}
	liqVal, _ := liquidity.Float64()
	if liqVal > 100000000 {
		return 0.001
	} else if liqVal > 10000000 {
		return 0.01
	} else if liqVal > 1000000 {
		return 0.05
	}
	return 0.1
}

func safeString(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
