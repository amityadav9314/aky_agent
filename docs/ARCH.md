# Architecture Overview: Dual-Transport AI Agent

This project follows a **Clean Architecture** (Service-oriented) pattern to decouple business logic from communication protocols.

## Core Components

1.  **Transport Layer (API)**:
    *   **REST (HTTP)**: Uses Gin to expose endpoints. Located in `internal/api/http`.
    *   **gRPC**: Uses standard gRPC server. Located in `internal/api/grpc`.
    *   Both transport layers are "thin"—they only handle request parsing, mapping to domain models, and error formatting.

2.  **Service Layer**:
    *   The `AgentService` interface (`internal/service`) is the single source of truth for business logic.
    *   Both REST and gRPC handlers call this service. This ensures that the agent behaves identically regardless of how it's called.

3.  **Domain Layer**:
    *   Located in `internal/domain`.
    *   Contains the pure data structures (Request, Response, Error) that the service operates on.

4.  **Infrastrucure (Agent Core)**:
    *   Located in `internal/agent`.
    *   Handles the recursive "Thought/Action/Observation" loop, LLM integration, and tool calling.

## Streaming Architecture

The system supports real-time streaming for AI responses:
- The **Agent** generates chunks.
- The **Service** exposes these chunks via a Go Channel (`<-chan StreamChunk`).
- The **gRPC Handler** consumes the channel and sends messages via a gRPC stream.
- The **REST Handler** (planned) can consume the same channel for Server-Sent Events (SSE).

## Process Flow

```mermaid
graph LR
    Client_REST[REST Client] -->|HTTP/JSON| REST_Handler[internal/api/http]
    Client_gRPC[gRPC Client] -->|Protobuf| gRPC_Handler[internal/api/grpc]
    
    REST_Handler -->|domain.Request| Service[internal/service]
    gRPC_Handler -->|domain.Request| Service
    
    Service -->|Agent Logic| Agent[internal/agent]
    Agent -->|LLM API| LLM[Groq/Gemma]
```
