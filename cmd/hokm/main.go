package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/ssh"
	"github.com/charmbracelet/wish"
	wishbubbletea "github.com/charmbracelet/wish/bubbletea"
	wishlogging "github.com/charmbracelet/wish/logging"
	"github.com/masoud/hokmCLI/ai"
	"github.com/masoud/hokmCLI/ranking"
	"github.com/masoud/hokmCLI/tui"
)

func main() {
	sshAddr := flag.String("ssh", "", "Start SSH Wish server on specified address, e.g. :2222")
	modelPath := flag.String("model", "", "trained policy checkpoint to use for bot moves")
	flag.Parse()

	// Initialize shared Global Leaderboard with baseline bots
	leaderboard := ranking.NewLeaderboard()
	var botPolicy ai.InferenceEngine
	if *modelPath != "" {
		policy, err := ai.LoadLinearPolicy(*modelPath)
		if err != nil {
			log.Fatalf("load trained model: %v", err)
		}
		botPolicy = policy
		log.Printf("Loaded trained policy from %s", *modelPath)
	}

	if *sshAddr != "" {
		startSSHServer(*sshAddr, leaderboard, botPolicy)
		return
	}

	// Default local terminal mode
	nickname, err := tui.LoadLocalNickname()
	if err != nil {
		log.Printf("could not load local profile: %v", err)
	}
	var userProfile *ranking.PlayerProfile
	if nickname != "" {
		userProfile = leaderboard.RegisterOrGetPlayer("user_masoud", nickname, ranking.TypeHuman)
	}
	model := tui.NewMenuModel(leaderboard, userProfile)
	model.SetBotPolicy(botPolicy)
	program := tea.NewProgram(model, tea.WithAltScreen())

	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running Hokm CLI: %v\n", err)
		os.Exit(1)
	}
}

func startSSHServer(addr string, lb *ranking.Leaderboard, botPolicy ai.InferenceEngine) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		host = "0.0.0.0"
		port = "2222"
	}

	teaHandler := func(s ssh.Session) (tea.Model, []tea.ProgramOption) {
		username := s.User()
		if username == "" {
			username = "Guest"
		}
		playerID := fmt.Sprintf("ssh_%s", username)
		profile := lb.RegisterOrGetPlayer(playerID, username, ranking.TypeHuman)

		m := tui.NewMenuModel(lb, profile)
		m.SetBotPolicy(botPolicy)
		return m, []tea.ProgramOption{tea.WithAltScreen()}
	}

	s, err := wish.NewServer(
		wish.WithAddress(net.JoinHostPort(host, port)),
		wish.WithHostKeyPath(".ssh/hokm_ed25519"),
		wish.WithMiddleware(
			wishbubbletea.Middleware(teaHandler),
			wishlogging.Middleware(),
		),
	)
	if err != nil {
		log.Fatalf("Could not create SSH server: %v", err)
	}

	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)

	log.Printf("♠ ♥ Hokm CLI SSH Server running on %s (Connect via: ssh localhost -p %s) ♦ ♣", net.JoinHostPort(host, port), port)
	go func() {
		if err = s.ListenAndServe(); err != nil && err != ssh.ErrServerClosed {
			log.Fatalf("SSH server listen error: %v", err)
		}
	}()

	<-done
	log.Println("Stopping SSH server...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		log.Fatalf("Shutdown error: %v", err)
	}
}
