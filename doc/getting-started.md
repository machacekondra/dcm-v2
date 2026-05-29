# Getting Started

This guide walks you through building and running DCM locally — starting the server, connecting an agent, creating a task, and verifying the result.

## Prerequisites

- Go 1.26 or later

## Building

From the repository root:

```bash
make build
```

This produces two binaries in `bin/`:
- `bin/dcm-server` — the control plane
- `bin/dcm-agent` — the environment agent

Alternatively, use `go run` directly (shown below).

## Step 1: Start the Server

The server exposes two ports: gRPC (for agents) and HTTP (for operators/API consumers).

```bash
./bin/dcm-server --grpc-addr=:9000 --http-addr=:8080
```

You should see:

```
level=INFO msg="gRPC server listening" addr=:9000
level=INFO msg="HTTP server listening" addr=:8080
```

The server is now ready to accept agent registrations and task submissions.

### Server Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--grpc-addr` | `:9000` | Address for the gRPC listener (agent communication) |
| `--http-addr` | `:8080` | Address for the HTTP REST API |

## Step 2: Start an Agent

In a second terminal, start an agent targeting an environment name (e.g. `staging`) and declaring the service types it provides:

```bash
./bin/dcm-agent --server=localhost:9000 --environment=staging --service-types=vm,container
```

You should see:

```
level=INFO msg="registered with server" agent_id=<uuid> environment=staging service_types="[vm container]" heartbeat_ttl=15
level=INFO msg="watching for tasks" environment=staging
```

The agent has:
1. Registered with the server, declaring its service types (vm, container)
2. Opened a gRPC stream to watch for incoming tasks

To also pass environment credentials (e.g. kubeconfig, API tokens), create a JSON file:

```json
{
  "kubeconfig": "/path/to/kubeconfig",
  "api_token": "my-secret-token"
}
```

Then pass it with `--credentials-file`:

```bash
./bin/dcm-agent --server=localhost:9000 --environment=staging \
  --service-types=vm,container --credentials-file=creds.json
```

### Agent Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--server` | `localhost:9000` | Server gRPC address to connect to |
| `--environment` | *(required)* | Environment name this agent manages |
| `--service-types` | *(required)* | Comma-separated service types (e.g. vm,container,cluster) |
| `--credentials-file` | *(optional)* | Path to a JSON file with environment credentials |

## Step 3: Create a Task

In a third terminal, submit a task via the HTTP API. You only need to specify the service type and its parameters — the server automatically selects an environment that has a ready agent for that service type:

```bash
curl -X POST http://localhost:8080/api/v1/tasks \
  -H 'Content-Type: application/json' \
  -d '{
    "service_type": "vm",
    "params": {
      "image": "ubuntu-22.04",
      "cpu": "4",
      "memory": "8Gi"
    }
  }'
```

The response contains the created task with `status: pending`, an assigned `id`, and the auto-selected `environment`.

## Step 4: Verify the Result

Wait a few seconds for the provider to finish, then query the task:

```bash
# List all tasks
curl -s http://localhost:8080/api/v1/tasks | jq .

# Or filter by environment
curl -s 'http://localhost:8080/api/v1/tasks?environment=staging' | jq .
```

You should see the task with:
- `status`: `succeeded`
- `environment`: auto-selected (e.g. `staging`)
- `assigned_agent`: the agent's UUID
- `outputs.vm_id`: a stub VM ID

Example output:

```json
[
  {
    "id": "e82a522f-e918-46b2-abfb-e034097a644f",
    "environment": "staging",
    "service_type": "vm",
    "params": {
      "image": "ubuntu-22.04",
      "cpu": "4",
      "memory": "8Gi"
    },
    "status": "succeeded",
    "status_message": "kubevirt stub executed task e82a522f-... successfully",
    "assigned_agent": "91b60861-...",
    "outputs": {
      "vm_id": "stub-vm-e82a522f-..."
    }
  }
]
```

## Step 5: Verify Agent Registration

Check which agents are connected:

```bash
curl -s http://localhost:8080/api/v1/agents | jq .
```

```json
[
  {
    "id": "91b60861-...",
    "environment": "staging",
    "hostname": "my-machine",
    "service_types": ["vm", "container"],
    "status": "ready",
    "last_heartbeat": "2026-05-29T13:13:33.022Z"
  }
]
```

## Running Multiple Agents

You can run multiple agents for different environments simultaneously:

```bash
# Terminal 2
./bin/dcm-agent --server=localhost:9000 --environment=staging --service-types=vm,container

# Terminal 3
./bin/dcm-agent --server=localhost:9000 --environment=production --service-types=vm,cluster
```

When you create a task with `"service_type": "vm"`, the server finds all ready agents that support `vm` and randomly picks one. The task is then routed to that agent's environment. If both `staging` and `production` agents support `vm`, the server picks one at random (scheduling with cost/resource/sovereignty constraints will be added later).

## What Happens Under the Hood

1. **Agent starts** — loads credentials (if provided), connects to the server
2. **Agent registers** — sends `Register` gRPC call with ID, environment, hostname, service types, and credentials
3. **Agent watches** — opens `WatchResourceTasks` server-streaming RPC filtered by environment
4. **Task created** — server finds agents matching the requested service type, picks one randomly, stores the task for that environment, and notifies watchers via channels
5. **Agent receives task** — spawns a TaskRunner goroutine
6. **TaskRunner executes** — reports `started` via `UpdateTaskStatus`, runs the provider, reports `succeeded`/`failed` with outputs
7. **Heartbeat** — agent sends periodic `Heartbeat` RPCs; server marks agents as `disconnected` if heartbeat lapses

## Stopping

Press `Ctrl+C` in each terminal to gracefully shut down the server and agents.
