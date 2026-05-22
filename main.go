package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/defi-scanner/m5/rpc"
	"github.com/defi-scanner/m5/tui"
)

func main() {
	fmt.Println("╔══════════════════════════════════════════════════════════════════════════════╗")
	fmt.Println("║       DeFi Multi-Chain Liquidity Pool Yield Scanner v1.0.0                  ║")
	fmt.Println("╠══════════════════════════════════════════════════════════════════════════════╣")
	fmt.Println("║  Initializing RPC Pollers...                                                ║")

	ethRPC := os.Getenv("ETH_RPC_URL")
	if ethRPC == "" {
		ethRPC = "https://eth.llamarpc.com"
	}

	solanaRPC := os.Getenv("SOLANA_RPC_URL")
	if solanaRPC == "" {
		solanaRPC = "https://api.mainnet-beta.solana.com"
	}

	poller, err := rpc.NewPoller(ethRPC, solanaRPC)
	if err != nil {
		fmt.Printf("║  Error creating poller: %v\n", err)
		fmt.Println("╚══════════════════════════════════════════════════════════════════════════════╝")
		os.Exit(1)
	}

	poller.Start()
	defer poller.Stop()

	fmt.Println("║  Ethereum RPC: " + truncateURL(ethRPC, 40))
	fmt.Println("║  Solana RPC:   " + truncateURL(solanaRPC, 40))
	fmt.Println("║  Starting TUI...                                                            ║")
	fmt.Println("╚══════════════════════════════════════════════════════════════════════════════╝")
	fmt.Println()

	model := tui.NewModel(poller)

	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Printf("Error running TUI: %v\n", err)
		os.Exit(1)
	}
}

func truncateURL(url string, maxLen int) string {
	if len(url) <= maxLen {
		return url
	}
	return url[:maxLen] + "..."
}
