package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"codechat/internal/bench"
	"codechat/internal/config"
	"codechat/internal/history"
	"codechat/internal/ollama"
	"codechat/internal/ui"
)

func main() {
	configPath := flag.String("config", "", "path to config file")
	profileName := flag.String("profile", "", "profile name (overrides config default)")
	modelName := flag.String("model", "", "model name override")
	temperature := flag.Float64("temperature", -1, "temperature override")
	sessionID := flag.String("session", "", "session ID to continue")
	ollamaURL := flag.String("url", "", "Ollama URL override")
	flag.Parse()

	// Load or create config.
	var cfg *config.AppConfig
	if *configPath != "" {
		var err error
		cfg, err = config.LoadConfig(*configPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
			os.Exit(1)
		}
	} else {
		cfg = config.DefaultConfig()
	}

	// Apply flag overrides.
	if *ollamaURL != "" {
		cfg.OllamaURL = *ollamaURL
	}
	if *profileName != "" {
		cfg.DefaultProfile = *profileName
	}
	if *modelName != "" {
		p, err := config.ActiveProfile(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error getting active profile: %v\n", err)
			os.Exit(1)
		}
		p.ModelName = *modelName
		cfg.Profiles[cfg.DefaultProfile] = *p
	}
	if *temperature >= 0 {
		p, err := config.ActiveProfile(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error getting active profile: %v\n", err)
			os.Exit(1)
		}
		p.Temperature = *temperature
		cfg.Profiles[cfg.DefaultProfile] = *p
	}

	// Expand ~ in history directory path.
	cfg.HistoryDir = config.ExpandHomePath(cfg.HistoryDir)

	// Create Ollama client.
	client := ollama.NewClient(cfg.OllamaURL)

	// Set up graceful shutdown on Ctrl+C.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	// Check Ollama connectivity.
	if err := client.Ping(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "Cannot connect to Ollama at %s: %v\n", cfg.OllamaURL, err)
		os.Exit(1)
	}

	// Create history store.
	store, err := history.NewStore(cfg.HistoryDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating history store: %v\n", err)
		os.Exit(1)
	}

	// Handle subcommands.
	args := flag.Args()
	if len(args) > 0 {
		switch args[0] {
		case "models":
			if err := listModels(ctx, client); err != nil {
				fmt.Fprintf(os.Stderr, "Error listing models: %v\n", err)
				os.Exit(1)
			}
			return
		case "sessions":
			if err := listSessions(store); err != nil {
				fmt.Fprintf(os.Stderr, "Error listing sessions: %v\n", err)
				os.Exit(1)
			}
			return
		case "bench":
			if err := runBench(ctx, args[1:], client, cfg); err != nil {
				fmt.Fprintf(os.Stderr, "Error running benchmark: %v\n", err)
				os.Exit(1)
			}
			return
		default:
			fmt.Fprintf(os.Stderr, "Unknown subcommand: %s\n", args[0])
			os.Exit(1)
		}
	}

	// Start interactive REPL.
	repl, err := ui.NewREPL(client, store, cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error initializing REPL: %v\n", err)
		os.Exit(1)
	}

	if *sessionID != "" {
		repl.SetSession(*sessionID)
	}

	if err := repl.Run(ctx); err != nil {
		if ctx.Err() != nil {
			// Graceful shutdown on Ctrl+C.
			fmt.Println("\nInterrupted.")
			return
		}
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func listModels(ctx context.Context, client *ollama.Client) error {
	models, err := client.ListModels(ctx)
	if err != nil {
		return err
	}

	if len(models) == 0 {
		fmt.Println("No models found.")
		return nil
	}

	fmt.Printf("%-30s  %10s  %-12s  %-15s  %s\n", "Name", "Size", "Family", "Parameters", "Quantization")
	fmt.Println("---------------------------------------------------------------------------------------------")
	for _, m := range models {
		sizeMB := float64(m.Size) / (1024 * 1024)
		fmt.Printf("%-30s  %8.0f MB  %-12s  %-15s  %s\n",
			m.Name, sizeMB, m.Details.Family, m.Details.ParameterSize, m.Details.QuantizationLevel)
	}
	return nil
}

func runBench(ctx context.Context, args []string, client *ollama.Client, cfg *config.AppConfig) error {
	fs := flag.NewFlagSet("bench", flag.ExitOnError)
	suitePath := fs.String("suite", "testdata/code_generation_suite.json", "path to test suite JSON")
	profiles := fs.String("profiles", "", "comma-separated profile names (default: all)")
	runs := fs.Int("runs", 3, "number of runs per test case")
	output := fs.String("output", "reports", "output directory for reports")
	if err := fs.Parse(args); err != nil {
		return err
	}

	suite, err := bench.LoadTestSuite(*suitePath)
	if err != nil {
		return fmt.Errorf("load test suite: %w", err)
	}

	// Determine which profiles to benchmark.
	var profileNames []string
	if *profiles != "" {
		profileNames = strings.Split(*profiles, ",")
	} else {
		for name := range cfg.Profiles {
			profileNames = append(profileNames, name)
		}
	}

	// Build profile configs map.
	profileConfigs := make(map[string]*config.ModelProfile, len(profileNames))
	for _, name := range profileNames {
		p, err := config.GetProfile(cfg, name)
		if err != nil {
			return fmt.Errorf("profile %q: %w", name, err)
		}
		profileConfigs[name] = p
	}

	benchCfg := bench.BenchConfig{
		Profiles:  profileNames,
		SuitePath: *suitePath,
		Runs:      *runs,
	}

	runner := bench.NewRunner(client, profileConfigs)
	fmt.Fprintf(os.Stderr, "Running benchmark: suite=%s, profiles=%v, runs=%d\n", suite.Name, profileNames, *runs)

	reports, err := runner.RunSuite(ctx, suite, benchCfg, func(status string) {
		fmt.Fprintf(os.Stderr, "  %s\n", status)
	})
	if err != nil {
		return err
	}

	// Generate comparison report.
	comparison := bench.Compare(reports)
	md := comparison.RenderMarkdown()
	csv := comparison.RenderCSV()

	fmt.Println(md)

	// Save reports.
	if err := os.MkdirAll(*output, 0o755); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}
	mdPath := filepath.Join(*output, "comparison.md")
	csvPath := filepath.Join(*output, "comparison.csv")
	if err := os.WriteFile(mdPath, []byte(md), 0o644); err != nil {
		return fmt.Errorf("write markdown report: %w", err)
	}
	if err := os.WriteFile(csvPath, []byte(csv), 0o644); err != nil {
		return fmt.Errorf("write CSV report: %w", err)
	}
	fmt.Fprintf(os.Stderr, "Reports saved to %s and %s\n", mdPath, csvPath)
	return nil
}

func listSessions(store *history.Store) error {
	sessions, err := store.ListSessions()
	if err != nil {
		return err
	}

	if len(sessions) == 0 {
		fmt.Println("No sessions found.")
		return nil
	}

	fmt.Printf("%-30s  %8s  %s\n", "ID", "Messages", "Last Activity")
	fmt.Println("--------------------------------------------------------------")
	for _, s := range sessions {
		lastAct := s.LastActivity.Format("2006-01-02 15:04:05")
		fmt.Printf("%-30s  %8d  %s\n", s.ID, s.MessageCount, lastAct)
	}
	return nil
}
