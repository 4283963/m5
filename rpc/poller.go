package rpc

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"time"

	"github.com/defi-scanner/m5/rpc/types"
)

type Poller struct {
	ethClient    *EthereumClient
	solanaClient *SolanaClient
	pools        []types.PoolData
	mu           sync.RWMutex
	interval     time.Duration
	ctx          context.Context
	cancel       context.CancelFunc
	
	errorCount   map[string]int
	errorMu      sync.RWMutex
}

func NewPoller(ethRPC, solanaRPC string) (*Poller, error) {
	ethClient, err := NewEthereumClient(ethRPC)
	if err != nil {
		return nil, fmt.Errorf("failed to create ethereum client: %w", err)
	}

	solanaClient, err := NewSolanaClient(solanaRPC)
	if err != nil {
		return nil, fmt.Errorf("failed to create solana client: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &Poller{
		ethClient:    ethClient,
		solanaClient: solanaClient,
		interval:     15 * time.Second,
		ctx:          ctx,
		cancel:       cancel,
		errorCount:   make(map[string]int),
	}, nil
}

func (p *Poller) Start() {
	go p.pollLoop()
}

func (p *Poller) Stop() {
	p.cancel()
}

func (p *Poller) GetPools() []types.PoolData {
	p.mu.RLock()
	defer p.mu.RUnlock()

	result := make([]types.PoolData, len(p.pools))
	copy(result, p.pools)
	return result
}

func (p *Poller) pollLoop() {
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	p.pollAll()

	for {
		select {
		case <-p.ctx.Done():
			return
		case <-ticker.C:
			p.pollAll()
		}
	}
}

func (p *Poller) pollAll() {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var allPools []types.PoolData

	wg.Add(2)

	go func() {
		defer wg.Done()
		ethPools := p.fetchEthereumPools()
		if ethPools != nil && len(ethPools) > 0 {
			mu.Lock()
			allPools = append(allPools, ethPools...)
			mu.Unlock()
		}
	}()

	go func() {
		defer wg.Done()
		solanaPools := p.fetchSolanaPools()
		if solanaPools != nil && len(solanaPools) > 0 {
			mu.Lock()
			allPools = append(allPools, solanaPools...)
			mu.Unlock()
		}
	}()

	wg.Wait()

	if len(allPools) > 0 {
		p.mu.Lock()
		p.pools = allPools
		p.mu.Unlock()
	}
}

func (p *Poller) fetchEthereumPools() []types.PoolData {
	ethPools, err := p.ethClient.FetchTopPools(10)
	if err != nil {
		p.recordError("ethereum", err)
		return p.getMockEthereumPools()
	}
	
	if ethPools == nil || len(ethPools) == 0 {
		p.recordError("ethereum", fmt.Errorf("empty pool list returned"))
		return p.getMockEthereumPools()
	}
	
	p.resetError("ethereum")
	return ethPools
}

func (p *Poller) fetchSolanaPools() []types.PoolData {
	solanaPools, err := p.solanaClient.FetchTopPools(10)
	if err != nil {
		p.recordError("solana", err)
		return p.getMockSolanaPools()
	}
	
	if solanaPools == nil || len(solanaPools) == 0 {
		p.recordError("solana", fmt.Errorf("empty pool list returned"))
		return p.getMockSolanaPools()
	}
	
	p.resetError("solana")
	return solanaPools
}

func (p *Poller) recordError(chain string, err error) {
	p.errorMu.Lock()
	defer p.errorMu.Unlock()
	
	p.errorCount[chain]++
	count := p.errorCount[chain]
	
	if count == 1 || count%10 == 0 {
		fmt.Printf("[WARN] %s RPC error (count: %d): %v\n", chain, count, err)
	}
}

func (p *Poller) resetError(chain string) {
	p.errorMu.Lock()
	defer p.errorMu.Unlock()
	
	if p.errorCount[chain] > 0 {
		fmt.Printf("[INFO] %s RPC recovered after %d errors\n", chain, p.errorCount[chain])
		p.errorCount[chain] = 0
	}
}

func (p *Poller) getMockEthereumPools() []types.PoolData {
	return []types.PoolData{
		{
			Chain:        types.Ethereum,
			ChainName:    "Ethereum",
			DEX:          types.UniswapV3,
			PoolAddress:  "0x88e6A0c2dDD26FEEb64F039a2c41296FcB3f5640",
			TokenA:       "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48",
			TokenB:       "0xC02aaA39b223FE8D0A0e5C4F27eAD9083C756Cc2",
			TokenASymbol: "USDC",
			TokenBSymbol: "WETH",
			Liquidity:    new(big.Float).SetFloat64(285000000),
			APR:          12.5,
			Slippage:     0.02,
			Volume24h:    new(big.Float).SetFloat64(45000000),
			Fee24h:       new(big.Float).SetFloat64(112500),
			LastUpdated:  time.Now().Unix(),
		},
		{
			Chain:        types.Ethereum,
			ChainName:    "Ethereum",
			DEX:          types.UniswapV3,
			PoolAddress:  "0x4e68Ccd3E89f51C3074ca5072bbAC773960dFa36",
			TokenA:       "0xC02aaA39b223FE8D0A0e5C4F27eAD9083C756Cc2",
			TokenB:       "0x2260FAC5E5542a773Aa44fBCfeDf7C193bc2C599",
			TokenASymbol: "WETH",
			TokenBSymbol: "WBTC",
			Liquidity:    new(big.Float).SetFloat64(156000000),
			APR:          8.3,
			Slippage:     0.05,
			Volume24h:    new(big.Float).SetFloat64(28000000),
			Fee24h:       new(big.Float).SetFloat64(70000),
			LastUpdated:  time.Now().Unix(),
		},
		{
			Chain:        types.Ethereum,
			ChainName:    "Ethereum",
			DEX:          types.SushiSwap,
			PoolAddress:  "0x397FF1542f962076d0BFE58eA045FfA2d34dAC80",
			TokenA:       "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48",
			TokenB:       "0xdAC17F958D2ee523a2206206994597C13D831ec7",
			TokenASymbol: "USDC",
			TokenBSymbol: "USDT",
			Liquidity:    new(big.Float).SetFloat64(89000000),
			APR:          5.2,
			Slippage:     0.01,
			Volume24h:    new(big.Float).SetFloat64(15000000),
			Fee24h:       new(big.Float).SetFloat64(37500),
			LastUpdated:  time.Now().Unix(),
		},
	}
}

func (p *Poller) getMockSolanaPools() []types.PoolData {
	return []types.PoolData{
		{
			Chain:        types.Solana,
			ChainName:    "Solana",
			DEX:          types.Raydium,
			PoolAddress:  "58oQChx4yWmvKdwLLZzBi4ChoCc2fqCUWBkwMihLYQo2",
			TokenA:       "So11111111111111111111111111111111111111112",
			TokenB:       "EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v",
			TokenASymbol: "SOL",
			TokenBSymbol: "USDC",
			Liquidity:    new(big.Float).SetFloat64(45000000),
			APR:          18.7,
			Slippage:     0.08,
			Volume24h:    new(big.Float).SetFloat64(12000000),
			Fee24h:       new(big.Float).SetFloat64(30000),
			LastUpdated:  time.Now().Unix(),
		},
		{
			Chain:        types.Solana,
			ChainName:    "Solana",
			DEX:          types.Raydium,
			PoolAddress:  "AVs9TA4nWDkGC3oSWmGVid8dVsQHBmxYizQToTi4tJzz",
			TokenA:       "So11111111111111111111111111111111111111112",
			TokenB:       "DezXAZ8z7PnrnRJjz3wXBoRgixCa6xjnB7YaB1pPB263",
			TokenASymbol: "SOL",
			TokenBSymbol: "BONK",
			Liquidity:    new(big.Float).SetFloat64(12000000),
			APR:          45.2,
			Slippage:     0.15,
			Volume24h:    new(big.Float).SetFloat64(8500000),
			Fee24h:       new(big.Float).SetFloat64(21250),
			LastUpdated:  time.Now().Unix(),
		},
		{
			Chain:        types.Solana,
			ChainName:    "Solana",
			DEX:          types.Orca,
			PoolAddress:  "7qbRF6YsyGuLUVs6Y1q64bdVrfe4ZcUUz1JRdoVNUJnm",
			TokenA:       "So11111111111111111111111111111111111111112",
			TokenB:       "JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN",
			TokenASymbol: "SOL",
			TokenBSymbol: "JUP",
			Liquidity:    new(big.Float).SetFloat64(28000000),
			APR:          22.4,
			Slippage:     0.10,
			Volume24h:    new(big.Float).SetFloat64(6200000),
			Fee24h:       new(big.Float).SetFloat64(15500),
			LastUpdated:  time.Now().Unix(),
		},
	}
}
