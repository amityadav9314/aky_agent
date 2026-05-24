# AKY Agent 🤖

AKY Agent is a powerful, extensible AI agent framework built in Go. It features a robust tool-calling system, support for multiple LLM providers, and a clean architecture that separates business logic from the transport layer.

## 🚀 Features

- **Agentic Logic**: Recursive thought/action/observation loop for complex problem solving.
- **Multi-LLM Support**: Built-in support for **Groq** and **Gemma** (via OpenAI-compatible APIs).
- **Extensible Tools**: Easily add new tools (e.g., `time`, `internet_search` via Tavily).
- **Clean Architecture**: Decoupled core logic using standard `context.Context`, making it portable for CLI, workers, or web services.
- **Observability**: Request-aware logging with unique Request IDs (CID) propagated throughout the stack.
- **Production Ready**: Includes a `Makefile`, health checks, and structured error handling.

---

## 📂 Project Structure

```text
├── cmd/                # Application entry point (main.go)
├── internal/
│   ├── agent/          # Core Agent logic, LLM interfaces, and Tool definitions
│   ├── app/            # Application bootstrapping and wiring
│   └── http/           # Gin-based HTTP handlers, routers, and middleware
├── pkg/
│   ├── httpclient/     # Resilient, context-aware HTTP client
│   ├── internetsearch/ # Third-party search integrations (Tavily)
│   └── logger/         # Context-aware structured logger
└── Makefile            # Build and development automation
```

---

## 🛠️ Getting Started

### Prerequisites

- **Go**: Version 1.21 or higher.
- **API Keys**:
  - [Groq API Key](https://console.groq.com/) (if using Groq).
  - [Tavily API Key](https://tavily.com/) (for internet search).

### Installation

1. Clone the repository:
   ```bash
   git clone https://github.com/amityadav9314/aky_agent.git
   cd aky_agent
   ```

2. Set up environment variables:
   ```bash
   cp env.example .env
   ```
   Edit `.env` and fill in your API keys and configuration.

### Usage

Use the included `Makefile` to manage the project:

- **Build**: `make build`
- **Run**: `make run`
- **Test**: `make test`

---

## 🔌 API Endpoints

### 1. Agent Query
Ask the agent a question. It will use available tools if necessary.

- **URL**: `/query`
- **Method**: `POST`
- **Body**:
  ```json
  {
    "query": "What is the current price of Bitcoin?"
  }
  ```

### 2. Health Check
- **URL**: `/health`
- **Method**: `GET`

---

## 🛠️ Development

### Adding a New Tool
1. Create a new struct in `internal/agent/tools/`.
2. Implement the `agent.Tool` interface:
   ```go
   type Tool interface {
       Name() string
       Description() string
       Run(ctx context.Context, input string) (string, error)
   }
   ```
3. Register it in `internal/app/app.go`.

### Adding a New LLM Provider
1. Implement the `agent.LLM` interface in `internal/agent/llm/`.
2. Register it in the agent initialization logic.

---

## 🗺️ Roadmap & TODO

Interested in contributing or want to see what is next for AKY Agent? Check out our [Roadmap & TODO List](docs/todo.md) for planned features and architecture updates.

---

## 📝 License

Distributed under the MIT License. See `LICENSE` for more information.

