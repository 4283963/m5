package tui

import (
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/defi-scanner/m5/rpc/types"
)

var (
	highlightStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFD700")).
			Bold(true)

	greenStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#00FF00"))

	redStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FF4444"))

	yellowStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFFF00"))

	blueStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#4488FF"))

	purpleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#AA44FF"))

	cyanStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#00FFFF"))

	selectedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FF69B4")).
			Bold(true)

	popupStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#FFD700")).
			Padding(1, 2)
)

type Model struct {
	table        table.Model
	strategy     *StrategyEngine
	results      []types.StrategyResult
	lastUpdate   time.Time
	
	selectedIndices map[int]bool
	showAnalysis    bool
	analysisResult  *DeepAnalysisResult
}

type DeepAnalysisResult struct {
	PoolA            PoolSummary
	PoolB            PoolSummary
	Leverage         float64
	InitialCapital   float64
	GasFeeEstimate   float64
	ProfitCurve      []ProfitPoint
	BreakevenPrice   float64
	MaxProfitPrice   float64
	MaxLossPrice     float64
	RiskRewardRatio  float64
	Recommendation   string
}

type PoolSummary struct {
	Name             string
	DEX              string
	APR              float64
	Slippage         float64
	Liquidity        float64
	ProjectedFeeAPY  float64
}

type ProfitPoint struct {
	PriceChange   float64
	PoolAProfit   float64
	PoolBProfit   float64
	NetProfit     float64
}

type StrategyEngine struct {
	rpcPoller PollerInterface
}

type PollerInterface interface {
	GetPools() []types.PoolData
}

func NewModel(poller PollerInterface) Model {
	columns := []table.Column{
		{Title: "Chain", Width: 10},
		{Title: "DEX", Width: 12},
		{Title: "Pool", Width: 20},
		{Title: "APR", Width: 8},
		{Title: "Slippage", Width: 10},
		{Title: "Liquidity", Width: 15},
		{Title: "Score", Width: 8},
		{Title: "Risk", Width: 10},
		{Title: "MEV%", Width: 8},
	}

	t := table.New(
		table.WithColumns(columns),
		table.WithFocused(true),
		table.WithHeight(12),
	)

	s := table.DefaultStyles()
	s.Header = s.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("240")).
		BorderBottom(true).
		Bold(true)

	s.Selected = s.Selected.
		Foreground(lipgloss.Color("229")).
		Background(lipgloss.Color("57")).
		Bold(false)

	t.SetStyles(s)

	return Model{
		table:           t,
		strategy:        &StrategyEngine{rpcPoller: poller},
		results:         make([]types.StrategyResult, 0),
		selectedIndices: make(map[int]bool),
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
		return tickMsg{Time: t}
	})
}

type tickMsg struct {
	Time time.Time
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "up", "k":
			m.table.MoveUp(1)
		case "down", "j":
			m.table.MoveDown(1)
		case "g":
			m.table.GotoTop()
		case "G":
			m.table.GotoBottom()
		case " ":
			m.toggleSelection()
		case "esc":
			m.showAnalysis = false
			m.analysisResult = nil
		case "enter":
			if len(m.selectedIndices) == 2 {
				m.performDeepAnalysis()
			}
		}
	case tickMsg:
		m.updateData()
		m.lastUpdate = msg.Time
		return m, tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
			return tickMsg{Time: t}
		})
	}

	return m, nil
}

func (m *Model) toggleSelection() {
	idx := m.table.Cursor()
	if m.selectedIndices[idx] {
		delete(m.selectedIndices, idx)
	} else {
		if len(m.selectedIndices) >= 2 {
			for k := range m.selectedIndices {
				delete(m.selectedIndices, k)
				break
			}
		}
		m.selectedIndices[idx] = true
	}
}

func (m *Model) performDeepAnalysis() {
	if len(m.selectedIndices) != 2 || len(m.results) < 2 {
		return
	}

	var selectedPools []types.PoolData
	for idx := range m.selectedIndices {
		if idx < len(m.results) {
			selectedPools = append(selectedPools, m.results[idx].Pool)
		}
	}

	if len(selectedPools) != 2 {
		return
	}

	result := m.calculateDeepAnalysis(selectedPools[0], selectedPools[1])
	m.analysisResult = result
	m.showAnalysis = true
}

func (m *Model) calculateDeepAnalysis(poolA, poolB types.PoolData) *DeepAnalysisResult {
	leverage := 2.0
	initialCapital := 10000.0

	liquidityA := 0.0
	if poolA.Liquidity != nil {
		liquidityA, _ = poolA.Liquidity.Float64()
	}
	liquidityB := 0.0
	if poolB.Liquidity != nil {
		liquidityB, _ = poolB.Liquidity.Float64()
	}

	feeA := 0.0
	if poolA.Fee24h != nil {
		feeA, _ = poolA.Fee24h.Float64()
	}
	feeB := 0.0
	if poolB.Fee24h != nil {
		feeB, _ = poolB.Fee24h.Float64()
	}

	gasFee := calculateGasFee(poolA.ChainName, leverage)

	profitCurve := calculateProfitCurve(
		poolA, poolB,
		leverage, initialCapital, gasFee,
	)

	breakeven := findBreakeven(profitCurve)
	maxProfitPoint := findMaxProfit(profitCurve)
	maxLossPoint := findMaxLoss(profitCurve)

	riskReward := 5.0
	if maxLossPoint.NetProfit != 0 {
		riskReward = (maxProfitPoint.NetProfit / abs(maxLossPoint.NetProfit))
		if riskReward > 10 {
			riskReward = 10
		}
	}

	projectedAPYA := 0.0
	if liquidityA > 0 {
		projectedAPYA = (feeA / liquidityA) * 365 * 100
	}
	projectedAPYB := 0.0
	if liquidityB > 0 {
		projectedAPYB = (feeB / liquidityB) * 365 * 100
	}

	recommendation := generateDeepRecommendation(
		riskReward, breakeven,
	)

	return &DeepAnalysisResult{
		PoolA: PoolSummary{
			Name:            fmt.Sprintf("%s/%s", poolA.TokenASymbol, poolA.TokenBSymbol),
			DEX:             string(poolA.DEX),
			APR:             poolA.APR,
			Slippage:        poolA.Slippage,
			Liquidity:       liquidityA,
			ProjectedFeeAPY: projectedAPYA,
		},
		PoolB: PoolSummary{
			Name:            fmt.Sprintf("%s/%s", poolB.TokenASymbol, poolB.TokenBSymbol),
			DEX:             string(poolB.DEX),
			APR:             poolB.APR,
			Slippage:        poolB.Slippage,
			Liquidity:       liquidityB,
			ProjectedFeeAPY: projectedAPYB,
		},
		Leverage:        leverage,
		InitialCapital:  initialCapital,
		GasFeeEstimate:  gasFee,
		ProfitCurve:     profitCurve,
		BreakevenPrice:  breakeven,
		MaxProfitPrice:  maxProfitPoint.PriceChange,
		MaxLossPrice:    maxLossPoint.PriceChange,
		RiskRewardRatio: riskReward,
		Recommendation:  recommendation,
	}
}

func calculateGasFee(chain string, leverage float64) float64 {
	var baseGas float64
	switch strings.ToLower(chain) {
	case "ethereum":
		baseGas = 15.0
	case "arbitrum":
		baseGas = 2.0
	case "polygon":
		baseGas = 0.5
	case "solana":
		baseGas = 0.01
	default:
		baseGas = 10.0
	}
	return baseGas * leverage * 1.5
}

func calculateProfitCurve(poolA, poolB types.PoolData, leverage, capital, gasFee float64) []ProfitPoint {
	priceChanges := []float64{-50, -40, -30, -20, -10, -5, 0, 5, 10, 20, 30, 40, 50}
	curve := make([]ProfitPoint, 0, len(priceChanges))

	for _, priceChange := range priceChanges {
		poolAProfit := calculateSinglePoolProfit(poolA, leverage, capital, priceChange)
		poolBProfit := calculateSinglePoolProfit(poolB, leverage, capital, priceChange)

		feeRewardA := calculateFeeReward(poolA, capital, priceChange)
		feeRewardB := calculateFeeReward(poolB, capital, priceChange)

		totalProfit := poolAProfit + poolBProfit + feeRewardA + feeRewardB - gasFee

		curve = append(curve, ProfitPoint{
			PriceChange: priceChange,
			PoolAProfit: poolAProfit + feeRewardA,
			PoolBProfit: poolBProfit + feeRewardB,
			NetProfit:   totalProfit,
		})
	}

	return curve
}

func calculateSinglePoolProfit(pool types.PoolData, leverage, capital, priceChange float64) float64 {
	positionValue := capital * leverage
	priceFactor := priceChange / 100.0

	impermanentLoss := calculateImpermanentLoss(priceFactor)

	baseProfit := positionValue * priceFactor * (1.0 - pool.Slippage*2.0)
	ilAdjustedProfit := baseProfit * (1.0 - impermanentLoss)

	liquidationRisk := 0.0
	if priceChange < -40 && leverage > 2.0 {
		liquidationRisk = 0.5
	} else if priceChange < -30 && leverage > 3.0 {
		liquidationRisk = 0.3
	}

	return ilAdjustedProfit * (1.0 - liquidationRisk)
}

func calculateImpermanentLoss(priceFactor float64) float64 {
	ratio := 1.0 + priceFactor
	if ratio <= 0 {
		return 1.0
	}
	sqrtRatio := sqrt(ratio)
	return 1.0 - (2.0 * sqrtRatio / (1.0 + ratio))
}

func calculateFeeReward(pool types.PoolData, capital, priceChange float64) float64 {
	liquidity := 0.0
	if pool.Liquidity != nil {
		liquidity, _ = pool.Liquidity.Float64()
	}
	if liquidity <= 0 {
		return 0
	}

	fee := 0.0
	if pool.Fee24h != nil {
		fee, _ = pool.Fee24h.Float64()
	}

	share := capital / liquidity
	dailyFee := fee * share
	priceImpact := 1.0 + abs(priceChange)/200.0

	return dailyFee * priceImpact * 30
}

func findBreakeven(curve []ProfitPoint) float64 {
	for i := 1; i < len(curve); i++ {
		if curve[i-1].NetProfit < 0 && curve[i].NetProfit >= 0 {
			prev := curve[i-1]
			curr := curve[i]
			if curr.NetProfit-prev.NetProfit != 0 {
				ratio := -prev.NetProfit / (curr.NetProfit - prev.NetProfit)
				return prev.PriceChange + (curr.PriceChange-prev.PriceChange)*ratio
			}
		}
	}
	return 0
}

func findMaxProfit(curve []ProfitPoint) ProfitPoint {
	maxPoint := curve[0]
	for _, point := range curve {
		if point.NetProfit > maxPoint.NetProfit {
			maxPoint = point
		}
	}
	return maxPoint
}

func findMaxLoss(curve []ProfitPoint) ProfitPoint {
	minPoint := curve[0]
	for _, point := range curve {
		if point.NetProfit < minPoint.NetProfit {
			minPoint = point
		}
	}
	return minPoint
}

func generateDeepRecommendation(riskReward, breakeven float64) string {
	if riskReward >= 3.0 && abs(breakeven) < 10.0 {
		return "STRONG BUY: Risk/Reward favorable. Breakeven close."
	} else if riskReward >= 2.0 {
		return "CAUTIOUS: Risk/Reward moderate. Consider lower leverage."
	}
	return "AVOID: Risk/Reward too low."
}

func (m *Model) updateData() {
	pools := m.strategy.rpcPoller.GetPools()

	m.results = m.strategy.evaluatePools(pools)

	rows := make([]table.Row, len(m.results))
	for i, result := range m.results {
		prefix := "  "
		if m.selectedIndices[i] {
			prefix = selectedStyle.Render(">>")
		}

		rows[i] = table.Row{
			result.Pool.ChainName,
			string(result.Pool.DEX),
			fmt.Sprintf("%s %s/%s", prefix, result.Pool.TokenASymbol, result.Pool.TokenBSymbol),
			formatAPR(result.Pool.APR),
			formatSlippage(result.Pool.Slippage),
			formatLiquidity(result.Pool.Liquidity),
			formatScore(result.Score),
			result.RiskLevel,
			formatMEV(result.MEVProbability),
		}
	}

	m.table.SetRows(rows)
}

func (m Model) View() string {
	var b strings.Builder

	b.WriteString(renderHeader())
	b.WriteString("\n")
	b.WriteString(m.table.View())
	b.WriteString("\n")

	if m.showAnalysis && m.analysisResult != nil {
		b.WriteString(renderAnalysisPopup(m.analysisResult))
		b.WriteString("\n")
	}

	b.WriteString(renderFooter(m.results, m.lastUpdate, len(m.selectedIndices)))

	return b.String()
}

func renderHeader() string {
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFD700")).
		Render("╔══════════════════════════════════════════════════════════════════════════════╗\n") +
		lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFD700")).
			Render("║       DeFi Multi-Chain Liquidity Pool Yield Scanner v1.0.0                  ║\n") +
		lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFD700")).
			Render("╚══════════════════════════════════════════════════════════════════════════════╝")
}

func renderAnalysisPopup(result *DeepAnalysisResult) string {
	var b strings.Builder

	b.WriteString(popupStyle.Render(renderAnalysisContent(result)))

	return b.String()
}

func renderAnalysisContent(result *DeepAnalysisResult) string {
	var b strings.Builder

	b.WriteString(highlightStyle.Render("═══ DEEP ANALYSIS: Leveraged Yield Farming ═══\n\n"))

	b.WriteString(fmt.Sprintf("  Pool A: %s (%s)\n", result.PoolA.Name, result.PoolA.DEX))
	b.WriteString(fmt.Sprintf("    APR: %.2f%% | Fee APY: %.2f%% | Slippage: %.4f%%\n",
		result.PoolA.APR, result.PoolA.ProjectedFeeAPY, result.PoolA.Slippage*100))

	b.WriteString(fmt.Sprintf("  Pool B: %s (%s)\n", result.PoolB.Name, result.PoolB.DEX))
	b.WriteString(fmt.Sprintf("    APR: %.2f%% | Fee APY: %.2f%% | Slippage: %.4f%%\n\n",
		result.PoolB.APR, result.PoolB.ProjectedFeeAPY, result.PoolB.Slippage*100))

	b.WriteString(fmt.Sprintf("  Capital: $%.2f | Leverage: %.1fx | Gas: $%.2f\n\n",
		result.InitialCapital, result.Leverage, result.GasFeeEstimate))

	b.WriteString(cyanStyle.Render("  ┌─ Profit/Loss Curve ──────────────────────────┐\n"))

	b.WriteString(renderProfitChart(result.ProfitCurve))

	b.WriteString(cyanStyle.Render("  └──────────────────────────────────────────────┘\n\n"))

	b.WriteString(fmt.Sprintf("  Breakeven: %+.1f%% | Max Profit: %+.1f%% | Max Loss: %+.1f%%\n",
		result.BreakevenPrice, result.MaxProfitPrice, result.MaxLossPrice))
	b.WriteString(fmt.Sprintf("  Risk/Reward: %.2f | %s\n",
		result.RiskRewardRatio,
		colorizeRecommendation(result.RiskRewardRatio)))

	b.WriteString("\n  Press ESC to close")

	return b.String()
}

func renderProfitChart(curve []ProfitPoint) string {
	var b strings.Builder

	width := 50
	height := 10

	var maxProfit, maxLoss float64
	for _, point := range curve {
		if point.NetProfit > maxProfit {
			maxProfit = point.NetProfit
		}
		if point.NetProfit < maxLoss {
			maxLoss = point.NetProfit
		}
	}

	range_ := maxProfit - maxLoss
	if range_ == 0 {
		range_ = 1
	}

	chart := make([][]string, height)
	for i := range chart {
		chart[i] = make([]string, width)
		for j := range chart[i] {
			chart[i][j] = " "
		}
	}

	zeroLine := int(float64(height-1) * (maxProfit / range_))
	if zeroLine < 0 {
		zeroLine = 0
	}
	if zeroLine >= height {
		zeroLine = height - 1
	}

	for i := 0; i < width; i++ {
		chart[zeroLine][i] = "─"
	}

	for idx, point := range curve {
		col := int(float64(idx) / float64(len(curve)-1) * float64(width-1))
		row := int(float64(height-1) * (maxProfit - point.NetProfit) / range_)

		if row < 0 {
			row = 0
		}
		if row >= height {
			row = height - 1
		}

		chart[row][col] = "*"

		if point.NetProfit >= 0 {
			chart[row][col] = greenStyle.Render("█")
		} else {
			chart[row][col] = redStyle.Render("█")
		}
	}

	b.WriteString(fmt.Sprintf("  $%+8.0f ", maxProfit))
	for j := 0; j < width; j++ {
		if j == 0 {
			b.WriteString("┌")
		} else if j == width-1 {
			b.WriteString("┐\n")
		} else {
			b.WriteString("─")
		}
	}

	for i := 0; i < height; i++ {
		label := fmt.Sprintf("  $%+8.0f ", maxProfit-float64(i)*range_/float64(height-1))
		b.WriteString(label)
		b.WriteString("│")
		for j := 0; j < width; j++ {
			b.WriteString(chart[i][j])
		}
		b.WriteString("│\n")
	}

	b.WriteString(fmt.Sprintf("  $%+8.0f ", maxLoss))
	for j := 0; j < width; j++ {
		if j == 0 {
			b.WriteString("└")
		} else if j == width-1 {
			b.WriteString("┘\n")
		} else {
			b.WriteString("─")
		}
	}

	b.WriteString("            ")
	for _, point := range curve {
		if int(point.PriceChange)%20 == 0 {
			b.WriteString(fmt.Sprintf("%4.0f%% ", point.PriceChange))
		}
	}
	b.WriteString("\n")

	return b.String()
}

func colorizeRecommendation(riskReward float64) string {
	if riskReward >= 3.0 {
		return greenStyle.Render("STRONG BUY")
	} else if riskReward >= 2.0 {
		return yellowStyle.Render("CAUTIOUS")
	}
	return redStyle.Render("AVOID")
}

func renderFooter(results []types.StrategyResult, lastUpdate time.Time, selectedCount int) string {
	var b strings.Builder

	if len(results) > 0 {
		best := results[0]
		b.WriteString(fmt.Sprintf(
			"\n  %s %s-%s on %s | APR: %.2f%% | Score: %.2f | Risk: %s\n",
			highlightStyle.Render("★ TOP POOL:"),
			best.Pool.TokenASymbol,
			best.Pool.TokenBSymbol,
			best.Pool.DEX,
			best.Pool.APR,
			best.Score,
			colorizeRisk(best.RiskLevel),
		))
	}

	timeStr := "N/A"
	if !lastUpdate.IsZero() {
		timeStr = lastUpdate.Format("15:04:05")
	}

	selectHint := ""
	if selectedCount == 0 {
		selectHint = "Space to select, Enter to analyze"
	} else if selectedCount == 1 {
		selectHint = "Select one more pool"
	} else if selectedCount == 2 {
		selectHint = "Press Enter for deep analysis"
	}

	b.WriteString(fmt.Sprintf(
		"\n  Last Update: %s | Pools: %d | Selected: %d/2 | %s\n",
		blueStyle.Render(timeStr),
		yellowStyle.Render(fmt.Sprintf("%d", len(results))),
		selectedStyle.Render(fmt.Sprintf("%d", selectedCount)),
		selectHint,
	))

	b.WriteString("  Keys: ↑↓ Navigate | Space Select | Enter Analyze | ESC Close | q Quit\n")

	return b.String()
}

func formatAPR(apr float64) string {
	color := greenStyle
	if apr > 30 {
		color = highlightStyle
	} else if apr < 5 {
		color = redStyle
	}
	return color.Render(fmt.Sprintf("%.2f%%", apr))
}

func formatSlippage(slippage float64) string {
	color := greenStyle
	if slippage > 0.1 {
		color = redStyle
	} else if slippage > 0.05 {
		color = yellowStyle
	}
	return color.Render(fmt.Sprintf("%.4f%%", slippage*100))
}

func formatLiquidity(liquidity *big.Float) string {
	if liquidity == nil {
		return "N/A"
	}
	val, _ := liquidity.Float64()
	if val >= 1e9 {
		return purpleStyle.Render(fmt.Sprintf("$%.2fB", val/1e9))
	} else if val >= 1e6 {
		return purpleStyle.Render(fmt.Sprintf("$%.2fM", val/1e6))
	}
	return purpleStyle.Render(fmt.Sprintf("$%.2fK", val/1e3))
}

func formatScore(score float64) string {
	color := greenStyle
	if score >= 80 {
		color = highlightStyle
	} else if score >= 60 {
		color = greenStyle
	} else if score >= 40 {
		color = yellowStyle
	} else {
		color = redStyle
	}
	return color.Render(fmt.Sprintf("%.2f", score))
}

func formatMEV(mev float64) string {
	color := greenStyle
	if mev > 0.6 {
		color = redStyle
	} else if mev > 0.3 {
		color = yellowStyle
	}
	return color.Render(fmt.Sprintf("%.2f%%", mev*100))
}

func colorizeRisk(risk string) string {
	switch risk {
	case "LOW":
		return greenStyle.Render(risk)
	case "MEDIUM":
		return yellowStyle.Render(risk)
	case "HIGH":
		return redStyle.Render(risk)
	case "EXTREME":
		return highlightStyle.Render(risk)
	default:
		return risk
	}
}

func (s *StrategyEngine) evaluatePools(pools []types.PoolData) []types.StrategyResult {
	results := make([]types.StrategyResult, len(pools))

	for i, pool := range pools {
		score := calculateScore(pool)
		mevProb := calculateMEVProbability(pool)
		riskLevel := determineRiskLevel(mevProb, pool.Slippage)
		recommendation := generateRecommendation(score, riskLevel, pool)

		results[i] = types.StrategyResult{
			Pool:           pool,
			Score:          score,
			RiskLevel:      riskLevel,
			MEVProbability: mevProb,
			Recommendation: recommendation,
		}
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].Score > results[j].Score
	})

	return results
}

func calculateScore(pool types.PoolData) float64 {
	aprScore := pool.APR * 2.0

	liquidityVal := 0.0
	if pool.Liquidity != nil {
		liquidityVal, _ = pool.Liquidity.Float64()
	}
	liquidityScore := 0.0
	if liquidityVal > 0 {
		liquidityScore = mathLog(liquidityVal) * 5.0
	}
	if liquidityScore < 0 {
		liquidityScore = 0
	}

	volumeVal := 0.0
	if pool.Volume24h != nil {
		volumeVal, _ = pool.Volume24h.Float64()
	}
	volumeScore := 0.0
	if liquidityVal > 0 {
		volumeScore = (volumeVal / liquidityVal) * 50.0
	}

	feeVal := 0.0
	if pool.Fee24h != nil {
		feeVal, _ = pool.Fee24h.Float64()
	}
	feeScore := 0.0
	if liquidityVal > 0 {
		feeScore = (feeVal / liquidityVal) * 100.0
	}

	slippagePenalty := pool.Slippage * 100.0

	rawScore := aprScore + liquidityScore + volumeScore + feeScore - slippagePenalty

	return (1.0 / (1.0 + exp(-rawScore/50.0))) * 100.0
}

func calculateMEVProbability(pool types.PoolData) float64 {
	slippageFactor := pool.Slippage * 5.0

	volumeVal := 0.0
	if pool.Volume24h != nil {
		volumeVal, _ = pool.Volume24h.Float64()
	}
	liquidityVal := 0.0
	if pool.Liquidity != nil {
		liquidityVal, _ = pool.Liquidity.Float64()
	}
	volumeFactor := 0.0
	if liquidityVal > 0 {
		volumeFactor = (volumeVal / liquidityVal)
	}
	if volumeFactor > 1.0 {
		volumeFactor = 1.0
	}

	var dexFactor float64
	switch pool.DEX {
	case types.UniswapV3:
		dexFactor = 0.3
	case types.UniswapV2:
		dexFactor = 0.5
	case types.Raydium:
		dexFactor = 0.4
	case types.Orca:
		dexFactor = 0.35
	case types.SushiSwap:
		dexFactor = 0.45
	default:
		dexFactor = 0.4
	}

	baseProbability := 0.1 + slippageFactor + volumeFactor*0.3 + dexFactor

	if baseProbability > 0.95 {
		return 0.95
	}
	return baseProbability
}

func determineRiskLevel(mevProbability, slippage float64) string {
	compositeRisk := mevProbability*0.7 + slippage*0.3

	if compositeRisk < 0.2 {
		return "LOW"
	} else if compositeRisk < 0.4 {
		return "MEDIUM"
	} else if compositeRisk < 0.6 {
		return "HIGH"
	}
	return "EXTREME"
}

func generateRecommendation(score float64, riskLevel string, pool types.PoolData) string {
	if score >= 80.0 && riskLevel == "LOW" {
		return fmt.Sprintf("EXCELLENT: %s-%s on %s. High yield minimal risk.",
			pool.TokenASymbol, pool.TokenBSymbol, pool.DEX)
	} else if score >= 70.0 {
		return fmt.Sprintf("GOOD: %s-%s on %s. Consider position sizing.",
			pool.TokenASymbol, pool.TokenBSymbol, pool.DEX)
	} else if score >= 50.0 {
		return fmt.Sprintf("MODERATE: %s-%s on %s. Monitor closely.",
			pool.TokenASymbol, pool.TokenBSymbol, pool.DEX)
	} else if riskLevel == "EXTREME" || riskLevel == "HIGH" {
		return fmt.Sprintf("CAUTION: %s-%s on %s. High MEV risk.",
			pool.TokenASymbol, pool.TokenBSymbol, pool.DEX)
	}
	return fmt.Sprintf("BELOW THRESHOLD: %s-%s on %s.",
		pool.TokenASymbol, pool.TokenBSymbol, pool.DEX)
}

func mathLog(x float64) float64 {
	if x <= 0 {
		return 0
	}
	return float64(mathLogHelper(x))
}

func mathLogHelper(x float64) float64 {
	result := 0.0
	factor := 1.0
	for x > 2 {
		x /= 2
		result += 0.6931471805599453
	}
	for x < 1 {
		x *= 2
		result -= 0.6931471805599453
	}
	x--
	for i := 1; i < 20; i++ {
		factor *= x
		if i%2 == 0 {
			result -= factor / float64(i)
		} else {
			result += factor / float64(i)
		}
	}
	return result
}

func exp(x float64) float64 {
	if x > 700 {
		return 1e308
	}
	if x < -700 {
		return 0
	}

	term := 1.0
	sum := 1.0
	for i := 1; i < 50; i++ {
		term *= x / float64(i)
		sum += term
		if term > -1e-10 && term < 1e-10 {
			break
		}
	}
	return sum
}

func sqrt(x float64) float64 {
	if x <= 0 {
		return 0
	}
	z := x
	for i := 0; i < 10; i++ {
		z = (z + x/z) / 2
	}
	return z
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func toJSON(v interface{}) string {
	data, _ := json.Marshal(v)
	return string(data)
}
