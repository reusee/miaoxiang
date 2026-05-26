package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/reusee/miaoxiang"
)

func main() {
	apiKey := os.Getenv("MX_APIKEY")
	if apiKey == "" {
		fmt.Fprintln(os.Stderr, "Error: MX_APIKEY environment variable not set")
		os.Exit(1)
	}
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	client := miaoxiang.NewClient(apiKey)
	ctx := context.Background()

	switch cmd {
	case "data":
		runData(ctx, client, args)
	case "search":
		runSearch(ctx, client, args)
	case "xuangu":
		runXuangu(ctx, client, args)
	case "zixuan":
		runZixuan(ctx, client, args)
	case "moni":
		runMoni(ctx, client, args)
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", cmd)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `Usage: mx <command> [options]

Commands:
  data     Query financial data
  search   Search financial news
  xuangu   Screen stocks
  zixuan   Manage self-selected stocks
  moni     Mock trading operations

Data:
  mx data <query>

Search:
  mx search <query>

Xuangu:
  mx xuangu <keyword>

Zixuan:
  mx zixuan get
  mx zixuan manage <instruction>

Moni:
  mx moni positions
  mx moni balance
  mx moni orders [--drt=<int>] [--status=<int>]
  mx moni buy [--market] <code> [<price>] <quantity>
  mx moni sell [--market] <code> [<price>] <quantity>
  mx moni cancel <orderID> <code>
  mx moni cancel-all
  mx moni post <text>
`)
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding JSON: %v\n", err)
	}
}

func runData(ctx context.Context, client *miaoxiang.Client, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Error: data requires a query argument")
		os.Exit(1)
	}
	query := strings.Join(args, " ")
	resp, err := client.Query(ctx, query)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error querying data: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}

func runSearch(ctx context.Context, client *miaoxiang.Client, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Error: search requires a query argument")
		os.Exit(1)
	}
	query := strings.Join(args, " ")
	resp, err := client.Search(ctx, query)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error searching news: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}

func runXuangu(ctx context.Context, client *miaoxiang.Client, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Error: xuangu requires a keyword argument")
		os.Exit(1)
	}
	keyword := strings.Join(args, " ")
	resp, err := client.ScreenStocks(ctx, keyword)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error screening stocks: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}

func runZixuan(ctx context.Context, client *miaoxiang.Client, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: mx zixuan get|manage <instruction>")
		os.Exit(1)
	}
	subcmd := args[0]
	switch subcmd {
	case "get":
		resp, err := client.GetSelfSelect(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		printJSON(resp)
	case "manage":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Error: manage requires an instruction")
			os.Exit(1)
		}
		instruction := strings.Join(args[1:], " ")
		resp, err := client.ManageSelfSelect(ctx, instruction)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		printJSON(resp)
	default:
		fmt.Fprintf(os.Stderr, "Unknown zixuan subcommand: %s\n", subcmd)
		os.Exit(1)
	}
}

func runMoni(ctx context.Context, client *miaoxiang.Client, args []string) {
	if len(args) == 0 {
		fmt.Fprintf(os.Stderr, "Usage: mx moni <command>\n")
		os.Exit(1)
	}
	cmd := args[0]
	rest := args[1:]
	switch cmd {
	case "positions":
		runMoniPositions(ctx, client)
	case "balance":
		runMoniBalance(ctx, client)
	case "orders":
		runMoniOrders(ctx, client, rest)
	case "buy":
		runMoniTrade(ctx, client, "buy", rest)
	case "sell":
		runMoniTrade(ctx, client, "sell", rest)
	case "cancel":
		runMoniCancel(ctx, client, rest)
	case "cancel-all":
		runMoniCancelAll(ctx, client)
	case "post":
		runMoniPost(ctx, client, rest)
	default:
		fmt.Fprintf(os.Stderr, "Unknown moni command: %s\n", cmd)
		os.Exit(1)
	}
}

func runMoniPositions(ctx context.Context, client *miaoxiang.Client) {
	resp, err := client.GetPositions(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}

func runMoniBalance(ctx context.Context, client *miaoxiang.Client) {
	resp, err := client.GetBalance(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}

func runMoniOrders(ctx context.Context, client *miaoxiang.Client, args []string) {
	drt := 0
	status := 0
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--drt":
			if i+1 < len(args) {
				drt, _ = strconv.Atoi(args[i+1])
				i++
			}
		case "--status":
			if i+1 < len(args) {
				status, _ = strconv.Atoi(args[i+1])
				i++
			}
		}
	}
	resp, err := client.GetOrders(ctx, drt, status)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}

func runMoniTrade(ctx context.Context, client *miaoxiang.Client, tradeType string, args []string) {
	market := false
	if len(args) > 0 && args[0] == "--market" {
		market = true
		args = args[1:]
	}
	if !market && len(args) < 3 || market && len(args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: mx moni %s [--market] <code> [<price>] <quantity>\n", tradeType)
		os.Exit(1)
	}
	code := args[0]
	var price float64
	var quantity int
	if market {
		quantity, _ = strconv.Atoi(args[1])
	} else {
		price, _ = strconv.ParseFloat(args[1], 64)
		quantity, _ = strconv.Atoi(args[2])
	}
	req := miaoxiang.TradeRequest{
		Type:           tradeType,
		StockCode:      code,
		Price:          price,
		Quantity:       quantity,
		UseMarketPrice: market,
	}
	resp, err := client.Trade(ctx, req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}

func runMoniCancel(ctx context.Context, client *miaoxiang.Client, args []string) {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: mx moni cancel <orderID> <code>")
		os.Exit(1)
	}
	req := miaoxiang.CancelOrderRequest{
		Type:      "order",
		OrderID:   args[0],
		StockCode: args[1],
	}
	resp, err := client.CancelOrder(ctx, req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}

func runMoniCancelAll(ctx context.Context, client *miaoxiang.Client) {
	req := miaoxiang.CancelOrderRequest{
		Type: "all",
	}
	resp, err := client.CancelOrder(ctx, req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}

func runMoniPost(ctx context.Context, client *miaoxiang.Client, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Error: post requires text")
		os.Exit(1)
	}
	text := strings.Join(args, " ")
	resp, err := client.NewPost(ctx, text)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	printJSON(resp)
}
