package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/aky/aky_agent/gen/agent"
	"github.com/charmbracelet/lipgloss"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var (
	titleStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FF79C6")).
		BorderStyle(lipgloss.DoubleBorder()).
		BorderForeground(lipgloss.Color("#BD93F9")).
		Padding(0, 2)

	promptStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#50FA7B"))

	sessionStyle = lipgloss.NewStyle().
		Foreground(lipgloss.Color("#8BE9FD")).
		Italic(true)

	errorStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FF5555"))

	dimStyle = lipgloss.NewStyle().
		Foreground(lipgloss.Color("#6272A4"))

	thinkingStyle = lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFB86C")).
		Italic(true)
)

func main() {
	grpcAddr := os.Getenv("AGENT_GRPC_URL")
	if grpcAddr == "" {
		grpcAddr = "localhost:8081"
	}

	// 1. Setup gRPC Connection
	conn, err := grpc.NewClient(grpcAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		fmt.Printf(errorStyle.Render("Failed to connect to gRPC server: %v\n"), err)
		os.Exit(1)
	}
	defer conn.Close()

	client := agent.NewAgentServiceClient(conn)

	clearScreen()
	fmt.Println(titleStyle.Render("  AKY Agent CLI (gRPC Mode)  "))
	fmt.Println()

	scanner := bufio.NewScanner(os.Stdin)

	fmt.Print(promptStyle.Render("User ID: "))
	scanner.Scan()
	userID := strings.TrimSpace(scanner.Text())
	if userID == "" {
		userID = "default"
	}

	sessionID := askForSession(scanner)

	fmt.Println()
	fmt.Println(sessionStyle.Render("User:    " + userID))
	fmt.Println(sessionStyle.Render("Session: " + sessionID))
	fmt.Println(dimStyle.Render("Type your message and press Enter. Type /quit to exit, /new for new session."))
	fmt.Println()

	for {
		fmt.Print(promptStyle.Render("You → "))
		if !scanner.Scan() {
			break
		}
		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}

		switch input {
		case "/quit", "/exit":
			fmt.Println(dimStyle.Render("\nGoodbye!"))
			return
		case "/new":
			sessionID = uuid.New().String()
			fmt.Println(sessionStyle.Render("\nNew session: " + sessionID))
			fmt.Println()
			continue
		}

		// 2. Execute Streaming Query
		streamAgent(client, sessionID, userID, input)
		fmt.Println()
	}
}

func askForSession(scanner *bufio.Scanner) string {
	fmt.Println(dimStyle.Render("Choose an option:"))
	fmt.Println("  " + promptStyle.Render("1") + " Create new session")
	fmt.Println("  " + promptStyle.Render("2") + " Use existing session ID")
	fmt.Println()
	fmt.Print(promptStyle.Render("Choice (1/2): "))

	if !scanner.Scan() {
		os.Exit(0)
	}

	choice := strings.TrimSpace(scanner.Text())
	if choice == "2" {
		fmt.Print(promptStyle.Render("Session ID: "))
		if !scanner.Scan() {
			os.Exit(0)
		}
		id := strings.TrimSpace(scanner.Text())
		if id != "" {
			return id
		}
	}

	return uuid.New().String()
}

func streamAgent(client agent.AgentServiceClient, sessionID, userID, query string) {
	ctx := context.Background()

	req := &agent.ExecuteRequest{
		Query:     query,
		SessionId: sessionID,
		UserId:    userID,
	}

	stream, err := client.Stream(ctx, req)
	if err != nil {
		fmt.Println(errorStyle.Render("Error starting stream: " + err.Error()))
		return
	}

	fmt.Print(thinkingStyle.Render("Agent → "))

	isFirstMessageChunk := true

	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			fmt.Println(errorStyle.Render("\nStream error: " + err.Error()))
			return
		}

		switch v := chunk.Data.(type) {
		case *agent.StreamChunk_IsThinking:
			// Only print thinking dots before the first actual message chunk
			if isFirstMessageChunk {
				fmt.Print(dimStyle.Render("."))
			}
		case *agent.StreamChunk_Message:
			if isFirstMessageChunk {
				// Clear the thinking dots
				fmt.Print("\r\033[K")
				fmt.Print(thinkingStyle.Render("Agent → "))
				isFirstMessageChunk = false
			}
			fmt.Print(v.Message.GetStringValue())
		case *agent.StreamChunk_Error:
			fmt.Printf("\n%s %s\n", errorStyle.Render("Agent Error:"), v.Error.Description)
		}
	}

	fmt.Println()
}


func clearScreen() {
	fmt.Print("\033[H\033[2J")
}
