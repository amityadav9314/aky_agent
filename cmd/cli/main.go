package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aky/aky_agent/internal/domain"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/google/uuid"
	"golang.org/x/term"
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

	spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
)

type restResponse struct {
	Response domain.Response `json:"response"`
	Error    string          `json:"error"`
}

func main() {
	baseURL := os.Getenv("AGENT_URL")
	if baseURL == "" {
		baseURL = "http://localhost:8080"
	}

	clearScreen()
	fmt.Println(titleStyle.Render("  AKY Agent CLI  "))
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
	fmt.Println(dimStyle.Render("Type your message and press Enter. Type /quit to exit, /new for new session, /clear to clear screen."))
	fmt.Println()

	width, _, _ := term.GetSize(int(os.Stdout.Fd()))
	if width == 0 {
		width = 120
	}

	renderer, _ := glamour.NewTermRenderer(
		glamour.WithAutoStyle(),
		glamour.WithWordWrap(width),
	)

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
		case "/clear":
			clearScreen()
			fmt.Println(titleStyle.Render("  AKY Agent CLI  "))
			fmt.Println(sessionStyle.Render("Session: " + sessionID))
			fmt.Println()
			continue
		}

		response, err := queryAgent(baseURL, sessionID, userID, input)
		if err != nil {
			fmt.Println(errorStyle.Render("Error: " + err.Error()))
			fmt.Println()
			continue
		}

		rendered, err := renderer.Render(response)
		if err != nil {
			fmt.Println(response)
		} else {
			fmt.Print(rendered)
		}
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

func queryAgent(baseURL, sessionID, userID, query string) (string, error) {
	done := make(chan struct{})
	go showSpinner(done)

	reqBody := domain.Request{
		Query:     query,
		SessionId: sessionID,
		UserId:    userID,
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		close(done)
		return "", err
	}

	resp, err := http.Post(
		baseURL+"/api/v1/agent-query",
		"application/json",
		bytes.NewReader(body),
	)
	close(done)
	fmt.Print("\r\033[K")

	if err != nil {
		return "", fmt.Errorf("could not reach server at %s: %w", baseURL, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var apiResp restResponse
	if err := json.Unmarshal(respBody, &apiResp); err != nil {
		return "", fmt.Errorf("invalid response: %s", string(respBody))
	}

	if apiResp.Error != "" {
		return "", fmt.Errorf("server error: %s", apiResp.Error)
	}

	if len(apiResp.Response.Errors) > 0 {
		return "", fmt.Errorf("agent error: %s", apiResp.Response.Errors[0].Description)
	}

	return fmt.Sprintf("%v", apiResp.Response.Data), nil
}

func showSpinner(done chan struct{}) {
	i := 0
	for {
		select {
		case <-done:
			return
		default:
			fmt.Printf("\r%s %s", spinnerFrames[i%len(spinnerFrames)], dimStyle.Render("Thinking..."))
			i++
			time.Sleep(80 * time.Millisecond)
		}
	}
}

func clearScreen() {
	fmt.Print("\033[H\033[2J")
}
