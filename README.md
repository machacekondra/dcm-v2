# DCM - Data Center Management

DCM is a control plane for managing data center resources using an agent-based model. Callers request a service type (e.g. VM, container, cluster) and the server automatically selects an available environment and dispatches the task to a matching agent.

## Architecture

```
                  ┌──────────────────────┐
                  │     DCM Server       │
                  │  (gRPC + HTTP API)   │
                  └──┬──────────────┬────┘
                     │              │
              gRPC   │              │  gRPC
                     │              │
               ┌─────▼───┐    ┌────▼────┐
               │  Agent   │    │  Agent  │
               │ (staging)│    │ (prod)  │
               └──────────┘    └─────────┘
```

**Server** holds in-memory state of agents and tasks, exposes a gRPC service for agent communication and an HTTP API for external clients.

**Agents** register with the server, declare the service types they provide (e.g. VM, container, cluster), supply environment credentials, send heartbeats, and watch for tasks assigned to their environment. Tasks are executed through pluggable providers (e.g. KubeVirt).

## Prerequisites

- Go 1.26+
- `protoc` with `protoc-gen-go` and `protoc-gen-go-grpc` (for regenerating proto code)

## Building

```sh
make build
```

Produces `bin/dcm-server` and `bin/dcm-agent`.

## Running

Start the server:

```sh
make run-server
# or
./bin/dcm-server --grpc-addr=:9000 --http-addr=:8080
```

Start an agent:

```sh
make run-agent
# or
./bin/dcm-agent --server=localhost:9000 --environment=staging --service-types=vm,container
```

Optionally pass a credentials file for the target environment:

```sh
./bin/dcm-agent --server=localhost:9000 --environment=staging \
  --service-types=vm,container --credentials-file=creds.json
```

The credentials file is a flat JSON object with key-value pairs (e.g. kubeconfig path, API tokens).

## Project Structure

```
cmd/
  dcm-server/       Server entry point
  dcm-agent/        Agent entry point
server/              Server implementation (gRPC service, HTTP API, state store)
agent/               Agent implementation
  provider/          Pluggable infrastructure providers (KubeVirt)
  taskrunner/        Task execution engine
proto/dcm/v1/        Protobuf service and message definitions
gen/dcm/v1/          Generated Go code from proto
internal/            Shared internal packages
```

## gRPC API

Defined in `proto/dcm/v1/dcm.proto`. Key RPCs:

| RPC | Description |
|-----|-------------|
| `Register` | Agent registers with the server |
| `Heartbeat` | Agent liveness check |
| `WatchResourceTasks` | Server-side stream of tasks for an environment |
| `UpdateTaskStatus` | Agent reports task progress/completion |
| `CreateTask` | Create a task by service type (environment auto-selected) |
| `GetTask` / `ListTasks` | Query tasks |
| `ListAgents` | List registered agents |

## Regenerating Proto Code

```sh
make proto-gen
```
